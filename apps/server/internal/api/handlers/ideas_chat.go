package handlers

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/openpost/backend/internal/ai"
	"github.com/openpost/backend/internal/api/middleware"
	"github.com/openpost/backend/internal/services/voiceprofiles"
	"github.com/uptrace/bun"
)

// IdeasChatHandler is the MaréPost "Ideias" chat: the person talks with the
// text model to shape one post, and a local image server draws its picture.
type IdeasChatHandler struct {
	db        *bun.DB
	auth      middleware.Authenticator
	generator ai.Generator
	model     string
	imageURL  string
	client    *http.Client
	running   sync.Mutex
	active    map[string]bool
}

const (
	ideasChatMaxMessages     = 30
	ideasChatMaxMessageChars = 4000
	ideasChatReplyTimeout    = 4 * time.Minute
	ideasChatImageTimeout    = 6 * time.Minute
	ideasChatMaxImageBytes   = 20 << 20
	ideasChatMaxRequestBytes = 256 << 10
)

func NewIdeasChatHandler(db *bun.DB, auth middleware.Authenticator, generator ai.Generator, model, imageURL string) *IdeasChatHandler {
	return &IdeasChatHandler{
		db: db, auth: auth, generator: generator, model: strings.TrimSpace(model),
		imageURL: strings.TrimRight(strings.TrimSpace(imageURL), "/"),
		client:   &http.Client{Timeout: ideasChatImageTimeout},
		active:   map[string]bool{},
	}
}

type IdeasChatMessage struct {
	Role    string `json:"role" enum:"user,assistant"`
	Content string `json:"content" maxLength:"4000"`
}

type IdeasChatReplyInput struct {
	Body struct {
		WorkspaceID string             `json:"workspace_id" minLength:"1" maxLength:"200"`
		Messages    []IdeasChatMessage `json:"messages" minItems:"1" maxItems:"30"`
		Caption     string             `json:"caption,omitempty" maxLength:"6000" doc:"Current post caption, if any"`
		ImagePrompt string             `json:"image_prompt,omitempty" maxLength:"2000" doc:"Current image description, if any"`
	}
}

type IdeasChatReplyOutput struct {
	Body struct {
		Reply          string `json:"reply"`
		Caption        string `json:"caption"`
		ImagePrompt    string `json:"image_prompt"`
		GenerateImage  bool   `json:"generate_image"`
		ImageAvailable bool   `json:"image_available"`
	}
}

type IdeasChatImageInput struct {
	Body struct {
		WorkspaceID string `json:"workspace_id" minLength:"1" maxLength:"200"`
		Prompt      string `json:"prompt" minLength:"1" maxLength:"2000"`
		Format      string `json:"format" enum:"quadrado,retrato,story" default:"retrato"`
	}
}

type IdeasChatImageOutput struct {
	Body struct {
		ImagePNG string `json:"image_png" doc:"Base64 PNG"`
		Seed     string `json:"seed"`
	}
}

type IdeasChatStatusInput struct {
	WorkspaceID string `query:"workspace_id" minLength:"1" maxLength:"200"`
}

type IdeasChatStatusOutput struct {
	Body struct {
		TextAvailable  bool `json:"text_available"`
		ImageAvailable bool `json:"image_available"`
	}
}

func (h *IdeasChatHandler) RegisterRoutes(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "ideas-chat-status",
		Method:      http.MethodGet,
		Path:        "/ideas-chat/status",
		Summary:     "Report whether the Ideas chat text and image engines are configured",
		Tags:        []string{tagMedia},
		Middlewares: huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
		Errors:      []int{400, 403},
	}, h.status)
	huma.Register(api, huma.Operation{
		OperationID:  "ideas-chat-reply",
		Method:       http.MethodPost,
		Path:         "/ideas-chat/reply",
		Summary:      "Continue the Ideas chat and return the updated post draft",
		Tags:         []string{tagMedia},
		MaxBodyBytes: ideasChatMaxRequestBytes,
		Middlewares:  huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
		Errors:       []int{400, 403, 429, 502, 503},
	}, h.reply)
	huma.Register(api, huma.Operation{
		OperationID:  "ideas-chat-image",
		Method:       http.MethodPost,
		Path:         "/ideas-chat/image",
		Summary:      "Draw the post image with the local image server",
		Tags:         []string{tagMedia},
		MaxBodyBytes: ideasChatMaxRequestBytes,
		Middlewares:  huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
		Errors:       []int{400, 403, 429, 502, 503},
	}, h.image)
}

func (h *IdeasChatHandler) requireEditor(ctx context.Context, workspaceID string) error {
	workspaceID = strings.TrimSpace(workspaceID)
	if workspaceID == "" {
		return huma.Error400BadRequest(errWorkspaceIDRequired)
	}
	if h.db == nil {
		return huma.Error503ServiceUnavailable("ideas chat is unavailable")
	}
	allowed, err := workspaceEditAllowed(ctx, h.db, workspaceID, middleware.GetUserID(ctx))
	if err != nil {
		return huma.Error500InternalServerError(errValidateWorkspaceAccess)
	}
	if !allowed {
		return huma.Error403Forbidden("workspace editor role required")
	}
	return nil
}

// acquire allows one running request of each kind per user: the local GPU can
// only serve one job at a time anyway.
func (h *IdeasChatHandler) acquire(kind string, ctx context.Context) (func(), bool) {
	key := kind + ":" + middleware.GetUserID(ctx)
	h.running.Lock()
	defer h.running.Unlock()
	if h.active[key] {
		return nil, false
	}
	h.active[key] = true
	return func() {
		h.running.Lock()
		delete(h.active, key)
		h.running.Unlock()
	}, true
}

func (h *IdeasChatHandler) status(ctx context.Context, input *IdeasChatStatusInput) (*IdeasChatStatusOutput, error) {
	if err := h.requireEditor(ctx, input.WorkspaceID); err != nil {
		return nil, err
	}
	output := &IdeasChatStatusOutput{}
	output.Body.TextAvailable = h.generator != nil && h.model != ""
	output.Body.ImageAvailable = h.imageURL != ""
	return output, nil
}

const ideasChatSystemPrompt = `Você é a assistente de criação de posts do MaréPost. Você conversa em português do Brasil com a pessoa dona da conta para criar UM post de Instagram por vez.

Regras:
- Responda SEMPRE com um objeto JSON com os campos reply, caption, image_prompt e generate_image. Nada fora do JSON.
- reply: sua fala curta no chat (1 a 3 frases), em português, dizendo o que você fez ou perguntando algo que falte. Não repita a legenda inteira no reply.
- caption: a legenda COMPLETA e atual do post, em português do Brasil, pronta para publicar: gancho na primeira linha, texto curto em 2 a 4 parágrafos separados por uma linha em branco, chamada para ação e de 3 a 8 hashtags na última linha. Ao ajustar, reescreva a legenda inteira já com o ajuste. Se a pessoa só estiver conversando sem ideia de post ainda, devolva a legenda atual sem mudar (ou vazia).
- image_prompt: descrição da imagem do post EM INGLÊS para um gerador de imagens (Stable Diffusion XL): assunto, composição, estilo, cores, luz, em uma frase longa separada por vírgulas. Não peça texto escrito dentro da imagem (o gerador erra letras). Ao ajustar a imagem, reescreva a descrição inteira já com o ajuste.
- generate_image: true quando a imagem precisa ser (re)desenhada agora: primeira ideia de post, ou quando a pessoa pediu mudança na imagem. false quando a mudança foi só no texto ou quando ainda falta informação.
- Prefira agir: faça a melhor versão com o que já sabe e, no máximo, sugira no reply um ajuste opcional. Só pergunte antes quando não houver assunto nenhum.
- Nunca invente preços, números ou fatos sobre os projetos da pessoa.
- Não use markdown (sem ** nem #títulos) na legenda; emojis com moderação.`

func ideasChatSchema() *ai.JSONSchema {
	return &ai.JSONSchema{
		Name:        "marepost_ideas_chat",
		Description: "Chat reply plus the current post caption and image description",
		Schema: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []string{"reply", "caption", "image_prompt", "generate_image"},
			"properties": map[string]any{
				"reply":          map[string]any{"type": "string"},
				"caption":        map[string]any{"type": "string"},
				"image_prompt":   map[string]any{"type": "string"},
				"generate_image": map[string]any{"type": "boolean"},
			},
		},
	}
}

func (h *IdeasChatHandler) reply(ctx context.Context, input *IdeasChatReplyInput) (*IdeasChatReplyOutput, error) {
	if err := h.requireEditor(ctx, input.Body.WorkspaceID); err != nil {
		return nil, err
	}
	if h.generator == nil || h.model == "" {
		return nil, huma.Error503ServiceUnavailable("a IA de texto não está configurada")
	}
	messages := input.Body.Messages
	if len(messages) == 0 || len(messages) > ideasChatMaxMessages {
		return nil, huma.Error400BadRequest("a conversa precisa ter de 1 a 30 mensagens")
	}
	if messages[len(messages)-1].Role != "user" || strings.TrimSpace(messages[len(messages)-1].Content) == "" {
		return nil, huma.Error400BadRequest("a última mensagem precisa ser sua")
	}
	release, ok := h.acquire("reply", ctx)
	if !ok {
		return nil, huma.Error429TooManyRequests("a IA ainda está respondendo a mensagem anterior")
	}
	defer release()

	var prompt strings.Builder
	if h.db != nil {
		if profile, err := voiceprofiles.New(h.db).Default(ctx, input.Body.WorkspaceID); err == nil {
			if voice, err := json.Marshal(profile.Definition); err == nil && string(voice) != "{}" {
				prompt.WriteString("Perfil de voz da conta (use como referência de tom):\n")
				prompt.Write(voice)
				prompt.WriteString("\n\n")
			}
		}
	}
	if caption := strings.TrimSpace(input.Body.Caption); caption != "" {
		prompt.WriteString("Legenda atual do post:\n<<<\n" + caption + "\n>>>\n\n")
	}
	if imagePrompt := strings.TrimSpace(input.Body.ImagePrompt); imagePrompt != "" {
		prompt.WriteString("Descrição atual da imagem:\n<<<\n" + imagePrompt + "\n>>>\n\n")
	}
	prompt.WriteString("Conversa até agora (a última fala é a que você deve atender):\n")
	for _, message := range messages {
		content := strings.TrimSpace(message.Content)
		if len([]rune(content)) > ideasChatMaxMessageChars {
			content = string([]rune(content)[:ideasChatMaxMessageChars])
		}
		speaker := "Pessoa"
		if message.Role == "assistant" {
			speaker = "Você"
		}
		prompt.WriteString(speaker + ": " + content + "\n")
	}

	requestCtx, cancel := context.WithTimeout(ctx, ideasChatReplyTimeout)
	defer cancel()
	result, err := h.generator.Generate(requestCtx, ai.GenerateRequest{
		Model:           h.model,
		SystemPrompt:    ideasChatSystemPrompt,
		UserPrompt:      prompt.String(),
		ResponseSchema:  ideasChatSchema(),
		MaxOutputTokens: 1500,
		ReasoningEffort: ai.ReasoningEffortNone,
	})
	if err != nil {
		log.Printf("ideas chat reply failed (%T): %v", err, err)
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, huma.Error502BadGateway("a IA demorou demais para responder; tente de novo")
		}
		return nil, huma.Error502BadGateway("a IA não respondeu; confira se o Ollama está ligado")
	}
	var parsed struct {
		Reply         string `json:"reply"`
		Caption       string `json:"caption"`
		ImagePrompt   string `json:"image_prompt"`
		GenerateImage bool   `json:"generate_image"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(result.Text)), &parsed); err != nil {
		return nil, huma.Error502BadGateway("a IA respondeu num formato inesperado; tente de novo")
	}
	output := &IdeasChatReplyOutput{}
	output.Body.Reply = strings.TrimSpace(parsed.Reply)
	output.Body.Caption = strings.TrimSpace(parsed.Caption)
	output.Body.ImagePrompt = strings.TrimSpace(parsed.ImagePrompt)
	output.Body.GenerateImage = parsed.GenerateImage && output.Body.ImagePrompt != ""
	output.Body.ImageAvailable = h.imageURL != ""
	if output.Body.Reply == "" {
		output.Body.Reply = "Pronto, atualizei o post."
	}
	return output, nil
}

func (h *IdeasChatHandler) image(ctx context.Context, input *IdeasChatImageInput) (*IdeasChatImageOutput, error) {
	if err := h.requireEditor(ctx, input.Body.WorkspaceID); err != nil {
		return nil, err
	}
	if h.imageURL == "" {
		return nil, huma.Error503ServiceUnavailable("o gerador de imagens local não está configurado")
	}
	format := input.Body.Format
	if format == "" {
		format = "retrato"
	}
	release, ok := h.acquire("image", ctx)
	if !ok {
		return nil, huma.Error429TooManyRequests("ainda estou desenhando a imagem anterior")
	}
	defer release()

	body, _ := json.Marshal(map[string]string{"prompt": strings.TrimSpace(input.Body.Prompt), "formato": format})
	requestCtx, cancel := context.WithTimeout(ctx, ideasChatImageTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost, h.imageURL+"/gerar", bytes.NewReader(body))
	if err != nil {
		return nil, huma.Error500InternalServerError("pedido de imagem inválido")
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := h.client.Do(request)
	if err != nil {
		log.Printf("ideas chat image failed (%T): %v", err, err)
		return nil, huma.Error502BadGateway("o gerador de imagens não respondeu; confira se ele está ligado no PC")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, ideasChatMaxImageBytes+1))
	if err != nil || len(data) > ideasChatMaxImageBytes {
		return nil, huma.Error502BadGateway("o gerador de imagens devolveu uma imagem inválida")
	}
	if response.StatusCode != http.StatusOK {
		log.Printf("ideas chat image server status %d: %s", response.StatusCode, truncateForLog(data))
		return nil, huma.Error502BadGateway(fmt.Sprintf("o gerador de imagens falhou (HTTP %d)", response.StatusCode))
	}
	if !bytes.HasPrefix(data, []byte("\x89PNG")) {
		return nil, huma.Error502BadGateway("o gerador de imagens não devolveu um PNG")
	}
	output := &IdeasChatImageOutput{}
	output.Body.ImagePNG = base64.StdEncoding.EncodeToString(data)
	output.Body.Seed = response.Header.Get("X-Seed")
	return output, nil
}

func truncateForLog(data []byte) string {
	const limit = 300
	if len(data) > limit {
		data = data[:limit]
	}
	return strings.ToValidUTF8(string(data), "?")
}
