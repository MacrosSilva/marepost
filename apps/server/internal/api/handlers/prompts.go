package handlers

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/openpost/backend/internal/api/middleware"
	"github.com/openpost/backend/internal/models"
	"github.com/uptrace/bun"
)

// Built-in prompts seeded on first request.
type PromptHandler struct {
	db             *bun.DB
	auth           middleware.Authenticator
	seedMu         sync.Mutex
	seeded         bool
	builtinPrompts []models.Prompt
}

func NewPromptHandler(db *bun.DB, authenticator middleware.Authenticator) *PromptHandler {
	return &PromptHandler{
		db:   db,
		auth: authenticator,
		builtinPrompts: []models.Prompt{
			// Bold & Provoking
			{ID: "builtin-001", Text: "Compartilhe uma opinião ousada, até meio extrema, sobre algo em que você acredita de verdade. Opiniões polêmicas puxam as melhores conversas — não suavize.", Example: "Opinião forte: a maioria das dicas de “growth hacking” é trabalho inútil fantasiado de estratégia. Postar todo dia não é estratégia. Postar com um ponto de vista é. Se você não sabe explicar o que um post deveria fazer, você não está crescendo — está fazendo barulho. Me convença do contrário.", Category: promptCategoryBoldProvoking, IsBuiltIn: true},
			{ID: "builtin-002", Text: "Qual “boa prática” muito aceita na sua área você acha que, na verdade, está errada?", Example: "Opinião impopular: a regra de “responder todo comentário” está prejudicando seu conteúdo. Fica lindo nos painéis, mas ensina o algoritmo que bate-boca é o que você faz. Eu respondo perguntas, agradeço elogios de verdade e ignoro provocação. Meus números subiram.", Category: promptCategoryBoldProvoking, IsBuiltIn: true},
			{ID: "builtin-003", Text: "O que quase todo mundo na sua área faz que, no fundo, você acha perda de tempo?", Example: "Vou falar: a maioria dos relatórios mensais é teatro. Passamos anos montando painéis que ninguém lia, e paramos. Hoje acompanhamos três números que realmente guiam decisões. Ninguém pediu o relatório antigo nem uma vez.", Category: promptCategoryBoldProvoking, IsBuiltIn: true},
			{ID: "builtin-004", Text: "Complete: “Todo mundo fala de X, mas ninguém quer admitir que...”", Example: "Todo mundo fala de equilíbrio entre vida e trabalho, mas ninguém quer admitir que quem “tem tudo” geralmente só mudou a régua. Parei de correr atrás de equilíbrio. Agora vivo em fases — trimestres puxados, depois descanso de verdade. Não é bonito, mas é honesto.", Category: promptCategoryBoldProvoking, IsBuiltIn: true},

			// Storytelling
			{ID: "builtin-005", Text: "Conte como você chegou ao que faz hoje. Esqueça a versão de LinkedIn — seja honesto.", Example: "Eu não planejei nada disso. Quatro anos atrás eu consertava planilhas às 2 da manhã, morrendo de tédio, e comecei a criar pequenas ferramentas para automatizar meu próprio trabalho. Esse projeto paralelo virou minha empresa. Não teve quadro dos sonhos. Teve um prazo, um processo quebrado e teimosia.", Category: promptCategoryStorytelling, IsBuiltIn: true},
			{ID: "builtin-006", Text: "Conte sobre um fracasso que acabou levando à sua maior vitória. O que você aprendeu de verdade?", Example: "Lançamos um produto que fracassou tanto que devolvemos o dinheiro de todos os clientes e apagamos a página de vendas. Custou 9 meses e muito orgulho. Mas a única função que as pessoas pediam para manter virou nosso produto mais vendido hoje. Fracasso quase sempre é só um dado que você ainda não estava pronto para ler.", Category: promptCategoryStorytelling, IsBuiltIn: true},
			{ID: "builtin-007", Text: "Descreva um momento em que tudo fez sentido. O que mudou depois disso?", Example: "O momento em que tudo fez sentido: um cliente escreveu “finalmente uma ferramenta que parece feita para gente como eu”. Tínhamos passado dois anos construindo para um público que inventamos. Depois disso, só fizemos funções que três clientes reais pediram. A receita triplicou em um ano.", Category: promptCategoryStorytelling, IsBuiltIn: true},
			{ID: "builtin-008", Text: "Qual decisão você quase não tomou e que mudou totalmente o seu caminho?", Example: "Quase recusei a ligação que mudou tudo. Eu estava ocupado, era um contato frio e eu estava a um clique de arquivar. Essa ligação virou nosso primeiro grande contrato. Lição: atenda as ligações estranhas. O caminho que você não consegue prever costuma ser o bom.", Category: promptCategoryStorytelling, IsBuiltIn: true},

			// Repurpose & FAQ
			{ID: "builtin-009", Text: "Qual pergunta você responde toda hora? Responda direito, de uma vez por todas.", Example: "Toda semana me perguntam a mesma coisa: “Quanto isso custa de verdade?” Então aqui vai a resposta real. O software é de graça. O custo é o seu tempo — umas 10 horas para configurar direito. O que você ganha são 5 horas de volta toda semana. Essa é a conta honesta que ninguém coloca no discurso de venda.", Category: promptCategoryRepurposeFAQ, IsBuiltIn: true},
			{ID: "builtin-010", Text: "O que as pessoas sempre entendem errado sobre o que você faz? Esclareça de vez.", Example: "Não, eu não “posto por você”. Eu te dou o sistema para você postar melhor sozinho — modelos, calendário, retorno constante. Cuidar do seu perfil por você é outro serviço. Os dois valem. Mas se você contratar um esperando o outro, vai se decepcionar.", Category: promptCategoryRepurposeFAQ, IsBuiltIn: true},
			{ID: "builtin-011", Text: "Transforme sua pergunta mais comum em conteúdo. Se as pessoas sempre perguntam, outras também têm a dúvida.", Example: "A pergunta nº 1 que recebo: “Como você acha tempo para escrever?” Minha resposta honesta: você não acha, você agenda. Escrevo 20 minutos antes da primeira reunião, todo dia, mesmo quando sai ruim. Texto ruim é mais rápido de consertar do que página em branco. Esse é o segredo todo.", Category: promptCategoryRepurposeFAQ, IsBuiltIn: true},
			{ID: "builtin-012", Text: "Qual conselho você vive dando em particular, mas nunca publicou?", Example: "Dou esse conselho aos clientes o tempo todo, mas nunca publiquei: pare de postar todo dia. A maioria das contas ganha mais com 3 posts fortes por semana do que com 7 esquecíveis. Constância importa, mas só se a qualidade passar da régua.", Category: promptCategoryRepurposeFAQ, IsBuiltIn: true},

			// Daily Updates
			{ID: "builtin-013", Text: "No que você está trabalhando hoje? Conte o que está na sua lista — e pergunte o que está na do seu público.", Example: "Minha lista de hoje: lançar a função de exportação, finalmente limpar os 40 rascunhos pela metade e ter uma conversa difícil com um fornecedor que já não dá conta. É uma terça comum e eu adoro. E na sua lista, o que tem hoje?", Category: promptCategoryDailyUpdates, IsBuiltIn: true},
			{ID: "builtin-014", Text: "Qual é o seu plano para o fim de semana? Conte o seu e pergunte o dos seus seguidores.", Example: "Plano do fim de semana: zero telas até domingo à tarde. Duas corridas longas, um jantar demorado e terminar um livro que estou “lendo” desde março. Esse descanso é sagrado — o eu de segunda-feira é outra pessoa. E vocês, o que vão fazer?", Category: promptCategoryDailyUpdates, IsBuiltIn: true},
			{ID: "builtin-015", Text: "Quais são suas 3 prioridades desta semana? Falar em voz alta torna real.", Example: "Três prioridades desta semana: 1) liberar o beta para 100 usuários, 2) decidir o preço até sexta, 3) responder todo retorno que chegar na caixa de entrada. Só isso. O resto espera. Quais são as suas três?", Category: promptCategoryDailyUpdates, IsBuiltIn: true},
			{ID: "builtin-016", Text: "Conte sua rotina da manhã. As partes chatas também — geralmente são as que mais geram identificação.", Example: "Minha rotina da manhã, sem filtro: acordo, passo o café, pulo a academia, fico 45 minutos olhando o e-mail, aí lembro da minha única tarefa e faço ela primeiro. O hábito que me salva é anotar essa tarefa antes de abrir qualquer outra coisa.", Category: promptCategoryDailyUpdates, IsBuiltIn: true},

			// How-To & Educational
			{ID: "builtin-017", Text: "Ensine algo que você domina. Divida em passos pequenos o bastante para um iniciante acompanhar.", Example: "Como fazer uma página de vendas que converte, em 4 passos. 1) Uma frase dizendo para quem é e o que a pessoa ganha. 2) Uma imagem do produto de verdade — nada de foto de banco. 3) Um botão. 4) Uma história de cinco linhas mostrando como funciona. Só isso. O resto é enfeite.", Category: promptCategoryHowTo, IsBuiltIn: true},
			{ID: "builtin-018", Text: "O que você levou anos para descobrir e hoje explicaria a alguém em 5 minutos?", Example: "Levei 4 anos para aprender o que hoje explico em 5 minutos: sua página de preços deve ter três opções, não duas. Com duas as pessoas travam. Com três elas têm uma referência, um alvo e uma saída. A conversa de venda diminui e a receita sobe.", Category: promptCategoryHowTo, IsBuiltIn: true},
			{ID: "builtin-019", Text: "Compartilhe um atalho, truque ou hábito que te economiza horas toda semana.", Example: "O truque que me economiza mais de 5 horas por semana: uma revisão toda sexta às 16h. Fecho todas as abas, passo toda ideia pela metade para uma lista só e escrevo as 3 prioridades da semana seguinte. Na segunda de manhã eu nunca “fico vendo o que fazer” — só começo.", Category: promptCategoryHowTo, IsBuiltIn: true},
			{ID: "builtin-020", Text: "Escreva um guia do “que não fazer” para quem está começando na sua área. Seja específico.", Example: "O que não fazer ao criar seu próprio produto: não construa a visão inteira — construa a menor coisa que resolve um problema real. Não pergunte aos amigos se ficou bom — eles vão dizer que sim. Não espere o lançamento perfeito — entregue para 10 desconhecidos e veja como eles usam.", Category: promptCategoryHowTo, IsBuiltIn: true},

			// Reflection & Growth
			{ID: "builtin-021", Text: "O que você aprendeu esta semana que realmente te surpreendeu?", Example: "Esta semana aprendi que nossos melhores clientes não foram os primeiros a se cadastrar — foram os que quase saíram e ficaram. Cada conversa com cliente em risco de cancelar nos ensinou mais do que qualquer cliente satisfeito. Quem quase vai embora é quem mais ensina.", Category: promptCategoryReflection, IsBuiltIn: true},
			{ID: "builtin-022", Text: "Qual erro você cometeu recentemente e o que faria diferente agora?", Example: "Erro recente: lancei uma função porque um cliente insistente exigiu, sem ver quantos outros iam usar. Duas semanas depois, quase ninguém usa. Da próxima vez vou pedir 3 clientes que pagariam por ela antes de construir qualquer coisa.", Category: promptCategoryReflection, IsBuiltIn: true},
			{ID: "builtin-023", Text: "O que você diria para você mesmo de um ano atrás? Seja específico — não vale só “acredite em você”.", Example: "Se eu pudesse falar comigo um ano atrás: pare de otimizar o painel que ninguém abre. As métricas que importam são clientes que ficam e clientes que indicam. E aquela contratação que está te tirando o sono? A resposta é sim. Em um mês você vai saber.", Category: promptCategoryReflection, IsBuiltIn: true},
			{ID: "builtin-024", Text: "Com o que você está lutando agora? Mostrar as partes difíceis cria conexão de verdade.", Example: "Sinceramente? Estou lutando com foco. Meus dias viraram uma sopa de reuniões e o trabalho de verdade fica para as 21h. Eu sei a solução — já até escrevi sobre ela. Então esta semana vou bloquear 2 horas toda manhã, sem exceção. Escrever aqui torna isso real.", Category: promptCategoryReflection, IsBuiltIn: true},

			// Engagement & Community
			{ID: "builtin-025", Text: "Pergunte aos seus seguidores: o que vocês queriam ter aprendido bem mais cedo na carreira?", Example: "Pergunta de carreira para todo mundo: o que você queria que alguém tivesse te contado no primeiro ano? Começo eu — ser bom no que faz importa menos do que ser fácil de trabalhar junto. Sua vez. Leio todas as respostas.", Category: promptCategoryEngagement, IsBuiltIn: true},
			{ID: "builtin-026", Text: "Solte uma opinião forte. Algo em que você acredita de verdade, nada seguro. Depois defenda.", Example: "Opinião forte: a semana de 4 dias é um luxo que a maioria das empresas ainda não pode bancar — e fingir o contrário é desonesto. Menos horas só funciona se o trabalho também diminuir. A maioria das equipes ainda se afoga em 5 dias de reuniões. Resolva as reuniões primeiro. Concorda ou discorda?", Category: promptCategoryEngagement, IsBuiltIn: true},
			{ID: "builtin-027", Text: "Complete a frase: “A única coisa que eu queria que mais gente entendesse sobre _____ é _____.”", Example: "A única coisa que eu queria que mais gente entendesse sobre ter uma startup é que é quase tudo chato. Nada glamouroso. Nada dramático. Só uma longa lista de pequenas decisões, tomadas direito, uma depois da outra, por anos. O “sucesso da noite para o dia” geralmente tem 2.000 terças-feiras silenciosas por trás.", Category: promptCategoryEngagement, IsBuiltIn: true},
			{ID: "builtin-028", Text: "Pergunte ao seu público: sobre o que devo escrever a seguir? Deixe que eles moldem seu conteúdo.", Example: "Estou postando há 3 meses e quero escrever o que vocês realmente querem ler. Escolham um: A) como conseguimos os primeiros 100 clientes, B) nossa conta real de preços, C) as ferramentas que usamos todo dia ou D) a análise do nosso pior lançamento. Comentem a letra. A vencedora sai esta semana.", Category: promptCategoryEngagement, IsBuiltIn: true},

			// Tools & Workflow
			{ID: "builtin-029", Text: "Qual ferramenta você recomendaria para qualquer pessoa da sua área, e por que ela realmente faz diferença?", Example: "Se você tem qualquer tipo de negócio, compre um segundo monitor. Não é ostentação — é a diferença entre comparar documentos lado a lado e dar alt+tab 80 vezes por dia. É a melhoria de produtividade mais barata que eu tenho. Menos interrupção é o ponto todo.", Category: promptCategoryToolsWorkflow, IsBuiltIn: true},
			{ID: "builtin-030", Text: "Qual mudança de processo ou fluxo de trabalho te deixou visivelmente mais produtivo?", Example: "A mudança que fez mais diferença: nenhuma reunião antes das 11h. Toda manhã agora tem 2 horas e meia de trabalho concentrado antes do mundo acordar. A equipe levou duas semanas para se acostumar e minha produção dobrou. Se você controla sua agenda, experimente.", Category: promptCategoryToolsWorkflow, IsBuiltIn: true},
			{ID: "builtin-031", Text: "Qual automação você montou recentemente e da qual se orgulha em silêncio? Mostre como funciona.", Example: "A automação de que mais me orgulho: todo e-mail comercial novo é etiquetado, pontuado e — se for prospecção fria — arquivado sozinho com uma resposta educada de “não temos interesse”. Minha caixa de entrada foi de 60 e-mails barulhentos por dia para 10 de verdade. Regras simples, 20 minutos de volta todo dia.", Category: promptCategoryToolsWorkflow, IsBuiltIn: true},
			{ID: "builtin-032", Text: "Como é o seu espaço de trabalho de verdade agora? Mostre a sua configuração — bagunçada ou não.", Example: "Meu espaço de trabalho agora: um notebook, um café, uma pilha de post-its que tenho medo de jogar fora e um cachorro dormindo no meu pé. Sem mesa elevada, sem iluminação chique. É sem glamour e funciona. Seu espaço não precisa ser bonito — precisa ser seu.", Category: promptCategoryToolsWorkflow, IsBuiltIn: true},

			// Behind the Scenes
			{ID: "builtin-033", Text: "O que as pessoas se surpreenderiam ao saber sobre como é o seu trabalho no dia a dia?", Example: "As pessoas acham que ter um SaaS é reunião de estratégia e demonstração de produto. Na real: 60% da minha semana é dizer não — para ideias de função, reuniões, “conversas rápidas” e parcerias. O trabalho é quase todo proteger: o planejamento, o tempo da equipe e o foco do produto.", Category: promptCategoryBehindScenes, IsBuiltIn: true},
			{ID: "builtin-034", Text: "Mostre algo de um projeto que está no meio do caminho — antes de ficar polido ou pronto.", Example: "Uma olhada sem filtro no que estamos construindo: uma busca que hoje está feia e lenta, mas que os usuários de teste continuam pedindo mesmo assim. O design ainda está cru. A estrutura dos dados está uma bagunça. Mas ver alguém usando nos ensinou mais do que qualquer planejamento. Progresso antes de acabamento.", Category: promptCategoryBehindScenes, IsBuiltIn: true},
			{ID: "builtin-035", Text: "Mostre o rascunho bagunçado, a coisa pela metade, o trabalho em andamento. As pessoas adoram ver o processo real.", Example: "Primeiro rascunho do nosso e-mail de preços: 6 parágrafos, 4 piadas, 3 “temos o prazer de anunciar!”. A versão que enviamos: 4 frases. O processo quase sempre é de tirar. Mostrar o meio bagunçado é a parte honesta — quase tudo que você admira começou como algo constrangedor.", Category: promptCategoryBehindScenes, IsBuiltIn: true},
			{ID: "builtin-036", Text: "Como você vai de uma página em branco (ou arquivo vazio) até algo pronto? Mostre o passo a passo.", Example: "Como vou da página em branco ao publicado: 1) escrevo uma frase horrível para quebrar o branco. 2) Escrevo o final primeiro para saber aonde vou. 3) Escrevo o meio mal feito. 4) Corto tudo que não serve ao ponto. 5) Leio em voz alta uma vez. Publicado. Feito é melhor que perfeito.", Category: promptCategoryBehindScenes, IsBuiltIn: true},

			// Wins & Milestones
			{ID: "builtin-037", Text: "Compartilhe uma vitória — recente ou que demorou a chegar. Não diminua. Você mereceu.", Example: "Hoje chegamos a 1.000 clientes pagantes. Esse número parecia impossível dois anos atrás, quando tínhamos 12. A todos que ficaram pelos bugs do beta, pelas mudanças de preço e pelos meses lentos — essa é para vocês. Agora de volta ao trabalho; os próximos 1.000 não vão esperar.", Category: promptCategoryWins, IsBuiltIn: true},
			{ID: "builtin-038", Text: "Que coisa pequena você concluiu hoje e da qual realmente se orgulha?", Example: "Pequena vitória: finalmente respondi os 14 e-mails que eu ia “responder já já” fazia duas semanas. Nenhum levou mais de 3 minutos. Minha cabeça está 10% mais leve. Tarefa pequena não precisa de grande embalo — só precisa ser feita.", Category: promptCategoryWins, IsBuiltIn: true},
			{ID: "builtin-039", Text: "Dê um destaque para alguém que tem feito um ótimo trabalho. Reconhecimento público vale muito.", Example: "Destaque público: nossa designer refez todo o cadastro inicial e a desistência no passo 3 caiu pela metade. Ela percebeu o que ninguém pediu para arrumar e arrumou mesmo assim. É esse tipo de dono que constrói empresas. Contrate quem resolve o que não é tarefa sua.", Category: promptCategoryWins, IsBuiltIn: true},
			{ID: "builtin-040", Text: "Qual pequena vitória pareceu muito maior por dentro do que por fora?", Example: "Um cliente me disse que nossa ferramenta “fez ele se sentir organizado pela primeira vez em um ano”. Isso não é métrica que dá para colocar num relatório. Mas vale mais do que qualquer número de receita. Algumas vitórias são pequenas por fora e enormes por dentro.", Category: promptCategoryWins, IsBuiltIn: true},

			// Curated Lists
			{ID: "builtin-041", Text: "Compartilhe 3 recursos — artigos, livros, ferramentas, vídeos — que mudaram de verdade seu jeito de trabalhar.", Example: "Três coisas que mudaram de verdade meu jeito de trabalhar: 1) Trabalho Focado, de Cal Newport — o motivo de eu bloquear minhas manhãs. 2) Um vídeo de 20 minutos sobre escrever e-mails que recebem resposta. 3) Um app simples de tarefas que quase apaguei duas vezes. Nenhum é novidade. Todos ficaram.", Category: promptCategoryCuratedLists, IsBuiltIn: true},
			{ID: "builtin-042", Text: "Quais são as 5 ferramentas que você realmente usa todo dia? Não as que você recomenda — as de que você depende.", Example: "As 5 ferramentas sem as quais eu não funciono: 1) um calendário, 2) um app de notas, 3) uma lista de tarefas, 4) o navegador, 5) e, sinceramente, café. Nada de gerenciador de projetos, painel chique ou pilha de IA. As ferramentas que importam são as que você realmente abre todo dia.", Category: promptCategoryCuratedLists, IsBuiltIn: true},
			{ID: "builtin-043", Text: "Se alguém te perguntasse por onde começar na sua área, o que você mandaria ler, assistir ou fazer primeiro?", Example: "Se você quer começar em conteúdo e marketing: não compre curso. Faça isto. Escolha um assunto que você conhece melhor que seus amigos. Escreva um post por dia durante 30 dias. Leia as respostas. Esse é o currículo inteiro. O curso que você vai poder pagar depois geralmente é só isso, com marca melhor.", Category: promptCategoryCuratedLists, IsBuiltIn: true},
			{ID: "builtin-044", Text: "Quem são 3 pessoas da sua área que valem a pena seguir? Diga por quê, não só quem.", Example: "Três pessoas com quem aprendo toda semana nesta área: uma pelas análises brutalmente honestas do que funciona, uma pelos passo a passos práticos que dá para copiar e uma que pensa dois anos à frente. Siga as três e você tem uma aula grátis toda manhã.", Category: promptCategoryCuratedLists, IsBuiltIn: true},

			// Predictions & Future
			{ID: "builtin-045", Text: "Para onde você acha, honestamente, que sua área vai nos próximos 5 anos? Faça uma previsão de verdade.", Example: "Previsão: em 5 anos, a maior parte dos softwares não vai ser vendida — vai ser montada. A próxima leva de empresas não vai construir produtos do zero; vai compô-los a partir de APIs melhores. Quem vai ganhar entende de fluxo de trabalho, não de código. A revolução do sem código é só o começo.", Category: promptCategoryPredictions, IsBuiltIn: true},
			{ID: "builtin-046", Text: "Qual tendência você tem acompanhado de perto? O que ela diz sobre o rumo das coisas?", Example: "Tendência que estou acompanhando: assistentes de IA que agem por você — reservam, agendam, até escrevem rascunhos. O sinal: a interface está saindo de “você digita, ele responde” para “você delega, ele faz”. As marcas que vão ganhar são as fáceis de delegar.", Category: promptCategoryPredictions, IsBuiltIn: true},
			{ID: "builtin-047", Text: "Qual tecnologia ou mudança emergente mais te empolga agora — e o que você acha que ela vai mudar de verdade?", Example: "O que mais me empolga: interfaces de voz que finalmente são boas. Não a piada de cinco anos atrás. Se falar com um software ficar tão natural quanto falar com um colega, toda a economia de apps se reorganiza em torno da voz. Estou construindo para isso.", Category: promptCategoryPredictions, IsBuiltIn: true},
			{ID: "builtin-048", Text: "O que na sua área você acha que vai estar completamente obsoleto em 10 anos?", Example: "Em 10 anos, o tradicional “integrar um novo funcionário” vai sumir — semanas de contexto, documentos e reuniões de integração substituídas por um assistente que já conhece suas ferramentas e seu histórico. O manual de integração vai parecer manual de fax. Está chegando.", Category: promptCategoryPredictions, IsBuiltIn: true},

			// Quick & Easy
			{ID: "builtin-049", Text: "Compartilhe um print de algo em que você está trabalhando agora. Sem precisar explicar.", Example: "Sem legenda. Só o estado atual do que estou construindo. [anexar print]", Category: promptCategoryQuickEasy, IsBuiltIn: true},
			{ID: "builtin-050", Text: "Que objeto na sua mesa ou no seu espaço tem uma história por trás?", Example: "Essa caneca trincada está na minha mesa há 6 anos. Foi o último brinde da minha primeira empresa antes de fecharmos. Guardo para lembrar que sobreviver também é uma habilidade. Algumas coisas na sua mesa não são bagunça — são prova.", Category: promptCategoryQuickEasy, IsBuiltIn: true},
			{ID: "builtin-051", Text: "Compartilhe uma frase que não sai da sua cabeça — e por que ela te pegou.", Example: "“Feito é melhor que perfeito.” Já ouvi isso cem vezes, mas só me pegou esta semana, quando entreguei algo que eu polia havia um mês. A versão crua recebeu 10 vezes mais retorno do que a perfeita teria recebido. Frase só gruda quando você viveu ela.", Category: promptCategoryQuickEasy, IsBuiltIn: true},
			{ID: "builtin-052", Text: "Qual foi a última aba aberta que não era trabalho? Seja sincero.", Example: "Minha última aba fora do trabalho: uma câmera ao vivo de papagaios-do-mar num penhasco na Islândia. Não sei por quê. Não conheço nenhum papagaio-do-mar. Mas ela está aberta em segundo plano há uma semana e é a coisa mais tranquila que eu tenho.", Category: promptCategoryQuickEasy, IsBuiltIn: true},

			// Developer
			{ID: "builtin-053", Text: "Qual código você escreveu e do qual realmente se orgulha? Conte o que o torna bom.", Example: "O código de que mais me orgulho tem 40 linhas e não mexo nele há 2 anos. É a função que monta sozinha nosso resumo semanal por e-mail. Sem reunião, sem relato de bug, sem “dá uma olhada nisso?”. O melhor código é o que você esquece porque simplesmente funciona.", Category: promptCategoryDeveloper, IsBuiltIn: true},
			{ID: "builtin-054", Text: "Qual bug levou tempo demais para você encontrar? Conte o momento em que finalmente entendeu.", Example: "O bug que me dominou por 3 dias: 0,1% dos pedidos perdia o desconto, aleatoriamente. A causa? Uma comparação de ponto flutuante. 19.99 !== 19.99 por causa de arredondamento na oitava casa decimal. Corrigi mudando um caractere e questionei minha carreira inteira por uma semana.", Category: promptCategoryDeveloper, IsBuiltIn: true},
			{ID: "builtin-055", Text: "Qual é sua stack atual e o que você mudaria se começasse do zero hoje?", Example: "Stack atual: um monolito sem graça, um banco de dados e muita contenção. Se eu começasse de novo, faria as mesmas escolhas sem graça. Cada decisão de tecnologia “esperta” que tomei trouxe curva de aprendizado, não função nova. Comece simples. Só adicione complexidade quando um usuário real pedir.", Category: promptCategoryDeveloper, IsBuiltIn: true},
			{ID: "builtin-056", Text: "Sobre qual biblioteca, framework ou ferramenta você mudou de opinião — para melhor ou para pior?", Example: "Eu odiava ORM. “SQL puro ou nada”, eu dizia. Aí entrei numa equipe que usava direito e percebi que meu ódio era do mau uso, não da ferramenta. Hoje escrevo 90% menos código repetitivo e minhas consultas continuam voando. Mudei de ideia completamente. E vocês, mudaram de lado sobre o quê?", Category: promptCategoryDeveloper, IsBuiltIn: true},
			{ID: "builtin-057", Text: "O que você construiu só para você e acabou sendo útil de verdade?", Example: "Fiz um scriptzinho para me lembrar de levantar — uma notificação que só diz “levanta, preguiçoso”. Três anos depois é a coisa mais instalada que já fiz, porque abri o código e 2.000 pessoas usam também. O melhor software começa como uma coceira egoísta.", Category: promptCategoryDeveloper, IsBuiltIn: true},
			{ID: "builtin-058", Text: "Como você aprende uma tecnologia nova? Mostre seu processo real, não a versão idealizada.", Example: "Meu processo real para aprender uma tecnologia nova: 1) leio o guia rápido e fico confuso. 2) Copio e colo um tutorial até quebrar. 3) Quebro de propósito para ver os erros. 4) Faço algo pequeno e ruim. 5) Leio a documentação com outros olhos. Não é elegante, mas o conhecimento fica.", Category: promptCategoryDeveloper, IsBuiltIn: true},
			{ID: "builtin-059", Text: "Qual conceito levou muito tempo para você entender de verdade — e o que finalmente fez ele fazer sentido?", Example: "Programação funcional levou anos para eu “pegar”, até que parei de decorar termos e me obriguei a escrever 10 funções sem nenhum estado mutável. O clique não veio de uma aula — veio de brigar com a restrição. Conceitos fazem sentido quando você bate na parede, não antes.", Category: promptCategoryDeveloper, IsBuiltIn: true},
			{ID: "builtin-060", Text: "Código aberto, projetos paralelos, freelance ou CLT — qual é sua combinação hoje e como chegou nela?", Example: "Minha combinação: um emprego fixo, um projeto paralelo que está “quase pronto” há 18 meses e uma biblioteca de código aberto com 10 downloads por semana que me dá mais alegria do que qualquer coisa que entreguei profissionalmente. Cheguei aqui aceitando que o projeto paralelo pode nunca sair — e ficando bem com isso.", Category: promptCategoryDeveloper, IsBuiltIn: true},

			// Building in Public (founder product posts)
			{ID: "builtin-061", Text: "Anuncie uma função que você acabou de lançar. Não só anuncie — mostre o que ela possibilita, com um detalhe específico e surpreendente.", Example: "Acabamos de lançar a tradução com um clique no nosso app. Parece pouco, né? Mas, olhando os dados, 40% das contas que mais pagam tinham clientes de fora. Quase não fizemos porque só 12% dos usuários pediram. Lição: não conte só quem quer uma função. Veja quem paga por ela.", Category: promptCategoryBuildInPublic, IsBuiltIn: true},
			{ID: "builtin-062", Text: "Conte uma decisão de produto que você desfez depois de conversar com clientes. Mostra que você pensa antes.", Example: "No mês passado íamos colocar modo escuro em tudo. Aí conversamos com 10 clientes. Todos disseram que nunca usariam no editor — só na tela de leitura. Cortamos 80% do escopo e lançamos em uma semana. Conversar com clientes venceu nosso planejamento de novo.", Category: promptCategoryBuildInPublic, IsBuiltIn: true},
			{ID: "builtin-063", Text: "Explique um “não” que você deu a um cliente. Explicar seu “não” gera confiança no seu “sim”.", Example: "Ontem um cliente pediu exportação em CSV. Dissemos não — por enquanto. Motivo: só 3 contas pediram, e fazer isso atrasaria a API que estamos entregando para o cliente que representa 60% da nossa receita. É prioridade, não rejeição. Se mais gente precisar, a gente sobe na fila. Diz aí nos comentários.", Category: promptCategoryBuildInPublic, IsBuiltIn: true},
			{ID: "builtin-064", Text: "Compartilhe uma métrica que você acompanha — mesmo uma desconfortável. Números específicos valem mais que promessas vagas de crescimento.", Example: "47 clientes cancelaram no mês passado. Mas o interessante é que conversamos com cada um. Motivo nº 1: nosso cadastro inicial demorava demais. Então estamos arrumando. Cancelamento só assusta quando você não sabe por que acontece. Agora a gente sabe.", Category: promptCategoryBuildInPublic, IsBuiltIn: true},
			{ID: "builtin-065", Text: "Revele todas as ferramentas que você usa para tocar sua empresa. As pessoas adoram ver como empresas funcionam por dentro.", Example: "Todas as ferramentas que usamos para tocar nossa startup com 4 pessoas: Notion para tudo que é escrito, Linear para bugs, uma ferramenta de análises de R$ 60 por mês e e-mail para o que temos medo de migrar. Total: uns R$ 900 por mês. Somos sem graça de propósito, para o dinheiro ir para o produto.", Category: promptCategoryBuildInPublic, IsBuiltIn: true},

			// Founder Story (posts about you)
			{ID: "builtin-066", Text: "Conte sua história de origem. Seguidores novos nunca ouviram — conte uma vez por trimestre.", Example: "Três anos atrás eu era gerente de produto e me afogava em 4 ferramentas diferentes só para publicar um post. Eu vivia pensando “por que uma ferramenta só não faz isso?”. Então fiz — mal feito, num fim de semana. Aquela gambiarra de fim de semana hoje atende milhares de criadores. As melhores histórias de origem começam com um incômodo, não com uma visão.", Category: promptCategoryFounderStory, IsBuiltIn: true},
			{ID: "builtin-067", Text: "Conte seu pior erro profissional e o que aprendeu. Vulnerabilidade gera confiança mais rápido que perfeição.", Example: "A pior contratação que já fiz: escolhi quem foi “simpático na entrevista” em vez de quem era “bom de verdade no trabalho”. Três meses e um projeto resgatado depois, aprendi a lição do jeito caro. Contratar é a única decisão em que devagar e desconfiado vence rápido e esperançoso.", Category: promptCategoryFounderStory, IsBuiltIn: true},
			{ID: "builtin-068", Text: "Mostre suas rotinas de fundador — inclusive as que você pula. Fundadores têm curiosidade em saber como outros trabalham.", Example: "Meus hábitos inegociáveis como fundador: 20 minutos de caminhada antes de qualquer reunião, uma hora sem tela depois do trabalho e anotar no papel a tarefa principal de amanhã antes de dormir. O que eu pulo quando a coisa aperta: a caminhada. O que nunca pulo: a lista no papel. Essa lista já salvou mais prazos do que qualquer outra coisa.", Category: promptCategoryFounderStory, IsBuiltIn: true},
			{ID: "builtin-069", Text: "Conte um conselho que você recebeu e ignorou — e o que aconteceu. Conteúdo de “olhando para trás” engaja porque todo mundo tem sua versão.", Example: "Um investidor me disse dois anos atrás: “seu preço está baixo demais e você está deixando dinheiro na mesa”. Ignorei — tinha medo de perder clientes. Subimos o preço 6 meses depois e perdemos 4 de 200 clientes. A receita subiu 30%. Ignorar bom conselho por medo sai caro.", Category: promptCategoryFounderStory, IsBuiltIn: true},
			{ID: "builtin-070", Text: "Assuma uma posição que a maioria da sua área não assume. Convide para o debate no final.", Example: "Opinião impopular: a maioria das startups não precisa de social media. Precisa que o fundador poste 3 vezes por semana durante 6 meses. Um social media pode amplificar uma voz. Mas não consegue criar uma do zero. A visão do fundador é o que realmente faz as pessoas seguirem a página de uma empresa. Concorda ou discorda?", Category: promptCategoryFounderStory, IsBuiltIn: true},

			// Industry Commentary (posts about your market)
			{ID: "builtin-071", Text: "Comente algo que está acontecendo na sua área agora — e o que as pessoas não estão vendo.", Example: "Todo mundo fala da IA substituindo equipes de conteúdo. O que estão deixando passar: o gargalo nunca foi escrever — foi o bom gosto. A IA faz cem versões; ainda precisa de alguém que saiba qual é a boa. As equipes que sobrevivem ficam melhores em editar, não mais rápidas em digitar.", Category: promptCategoryIndustry, IsBuiltIn: true},
			{ID: "builtin-072", Text: "Desmistifique algo que quem é da área sabe, mas quem é de fora não.", Example: "Muita gente acha que post “viral” é sorte. Veja como funciona de verdade: a primeira hora decide tudo. Um post com engajamento forte logo no início é mostrado para mais gente, que gera mais engajamento — é um ciclo que se multiplica, não uma loteria. Por isso horário e um público fiel engajado importam mais do que os deuses do algoritmo.", Category: promptCategoryIndustry, IsBuiltIn: true},
			{ID: "builtin-073", Text: "Faça uma previsão ousada e específica sobre o seu mercado. Esteja disposto a errar.", Example: "Previsão: em 2 anos, a “agência de redes sociais” vai ser um modelo de negócio em extinção. As ferramentas estão ficando boas a ponto de um fundador com IA fazer o que uma agência de 5 pessoas fazia. O que não vai morrer: estratégia e voz. As agências que vendem execução estão em apuros. As que vendem visão vão prosperar.", Category: promptCategoryIndustry, IsBuiltIn: true},
			{ID: "builtin-074", Text: "Compare duas abordagens, ferramentas ou estratégias para um caso de uso. Mostre quando cada uma faz sentido.", Example: "Postar todo dia ou toda semana: para marca pessoal, todo dia funciona — o algoritmo premia volume para pessoas. Para perfil de empresa, toda semana ganha — um post forte vale mais que sete fracos, e empresas precisam proteger o nome. Objetivos diferentes, ritmos diferentes. Escolha pela conta, não pela moda.", Category: promptCategoryIndustry, IsBuiltIn: true},
			{ID: "builtin-075", Text: "Analise algo que uma empresa ou pessoa respeitada faz de um jeito diferente. Aproveite a credibilidade dela.", Example: "O Notion faz a integração de um jeito diferente de todo mundo: não te ensina o produto. Te entrega uma página em branco e deixa você brincar. A maioria dos SaaS te obriga a passar por 10 passos antes. O Notion aposta que explorar vence instruir. Às vezes a melhor experiência de produto é sair da frente.", Category: promptCategoryIndustry, IsBuiltIn: true},

			// Team & Culture (posts about your people)
			{ID: "builtin-076", Text: "Dê boas-vindas a alguém novo na equipe com um motivo específico de empolgação. A pessoa vai compartilhar e ampliar seu alcance.", Example: "A Maria acabou de chegar como nossa primeira contratação de marketing. Por que estou empolgado: no último emprego ela levou uma newsletter de 2 mil para 60 mil inscritos sem nenhum anúncio pago — sendo útil sem parar. Ela podia ter ido para qualquer lugar; escolheu uma equipe de 4 pessoas. Bem-vinda. Vamos aprender muito com você.", Category: promptCategoryTeamCulture, IsBuiltIn: true},
			{ID: "builtin-077", Text: "Dê destaque à sua equipe, não a você. Conte a história por trás.", Example: "Destaque para nossa líder de suporte, que reescreveu em silêncio todos os artigos de ajuda este mês. Ninguém pediu, não estava no planejamento — ela só viu que a documentação estava ruim e arrumou. Chamados começando com “a documentação mandou fazer isso” caíram 40%. O melhor trabalho é o que ninguém atribui.", Category: promptCategoryTeamCulture, IsBuiltIn: true},
			{ID: "builtin-078", Text: "Explique como você pensa a montagem de equipes. O que você realmente prioriza?", Example: "A gente não contrata por “encaixe cultural”. Essa expressão geralmente quer dizer “parecido com a gente”. Contratamos por curiosidade e senso de dono — gente que pergunta “por que estamos fazendo isso?” e resolve o que não é tarefa sua. Uma equipe de donos vence uma equipe de amigos sempre. Eles podem virar amigos também. Isso acontece naturalmente.", Category: promptCategoryTeamCulture, IsBuiltIn: true},
			{ID: "builtin-079", Text: "Mostre como é trabalhar na sua empresa de verdade.", Example: "Como é nossa reunião geral de segunda: 30 minutos, quatro slides — vitórias, bloqueios, frases de clientes e uma pergunta para a sala. Sem teatro de status. A regra: se está no quadro do projeto, não se repete na reunião. Segundas às 9h30. De terça a sexta é para trabalhar.", Category: promptCategoryTeamCulture, IsBuiltIn: true},
			{ID: "builtin-080", Text: "Mostre um dos seus valores por meio de uma história real e específica. Não liste valores — demonstre.", Example: "Um dos nossos valores é “sem graça é elogio”. Veja como isso ficou na semana passada: um cliente pediu uma função mirabolante. Entregamos a versão estável do que ele realmente precisava — na metade do tempo, sem nenhuma queda. Deslumbrar é fácil. Ser confiável é que é ostentação de verdade.", Category: promptCategoryTeamCulture, IsBuiltIn: true},

			// Lessons & Frameworks (posts that teach)
			{ID: "builtin-081", Text: "Dê às pessoas um modelo mental que elas possam aplicar a uma decisão comum.", Example: "Como decido o que construir a seguir, em 3 filtros: 1) 3 clientes pagantes vão usar isso este mês? 2) Dá para entregar em 2 semanas? 3) Deixa o produto mais fácil de explicar? Se falhar em qualquer filtro, espera. Esse método já matou mais de 20 ideias “geniais” — e matou bem.", Category: promptCategoryLessons, IsBuiltIn: true},
			{ID: "builtin-082", Text: "Recomende um livro, podcast ou artigo com contexto — a ideia principal e por que ela importou.", Example: "Este livro mudou como penso sobre dinheiro: A Psicologia Financeira. A ideia principal: ir bem com dinheiro tem pouco a ver com o quanto você é inteligente e muito a ver com como você se comporta. Eu já tinha ouvido todas as dicas de finanças. Ler o porquê por trás delas foi o que fez elas ficarem.", Category: promptCategoryLessons, IsBuiltIn: true},
			{ID: "builtin-083", Text: "Escreva uma carta para o seu eu do passado. O formato clássico, porque funciona.", Example: "5 coisas que eu diria para mim quando abri esta empresa: 1) Seu primeiro preço vai estar errado — suba antes. 2) Os clientes que você perde são a melhor pesquisa que vai ter. 3) Lance a versão feia hoje. 4) Seu trimestre “ruim” é normal, não é crise. 5) Vai ficar tudo bem. Talvez não a última.", Category: promptCategoryLessons, IsBuiltIn: true},
			{ID: "builtin-084", Text: "Desafie o senso comum com algo que você aprendeu do jeito difícil.", Example: "Uma coisa contraintuitiva que aprendi: postar menos faz crescer mais rápido. Passamos meses com conteúdo diário e não saímos do lugar. Reduzimos para 3 posts fortes por semana, cada um com um ponto claro, e o alcance quase dobrou. O algoritmo premia quem lê até o fim, não volume. Mais posts só dão mais chances de as pessoas passarem reto.", Category: promptCategoryLessons, IsBuiltIn: true},
			{ID: "builtin-085", Text: "Dê de presente algo realmente útil — um modelo, documento ou método.", Example: "Aqui está o modelo exato que usamos para escrever nossa newsletter semanal. Quatro seções: 1) Uma coisa que aprendemos. 2) Uma ferramenta que nos poupou tempo. 3) Um erro que cometemos. 4) Uma coisa que nos empolga. Só isso. Pode copiar. Levamos um ano para aprender que constância vence esperteza.", Category: promptCategoryLessons, IsBuiltIn: true},

			// Engagement Starters (posts that spark conversation)
			{ID: "builtin-086", Text: "Faça uma pergunta simples que as pessoas realmente queiram responder. Responda a sua primeiro.", Example: "Fundadores: qual ferramenta é indispensável para tocar a empresa de vocês? Começo eu — a nossa é um app de tarefas de R$ 45 por mês, o resto é negociável. Sua vez.", Category: promptCategoryEngageStart, IsBuiltIn: true},
			{ID: "builtin-087", Text: "Convide outras pessoas a dar suas opiniões fortes. Dê a sua primeiro.", Example: "Qual opinião impopular você tem sobre o mercado de SaaS? Começo eu: a maioria das páginas de preço é copiada uma da outra, e ninguém pensa no próprio preço desde que definiu. Sua vez. Vou responder as melhores.", Category: promptCategoryEngageStart, IsBuiltIn: true},
			{ID: "builtin-088", Text: "Faça uma enquete sobre uma pergunta cuja resposta você realmente não sabe.", Example: "O que importa mais para uma startup no começo? A) um produto incrível ou B) um canal de divulgação próprio. Tenho um palpite, mas quero o seu. Vote abaixo — e defenda sua escolha nos comentários.", Category: promptCategoryEngageStart, IsBuiltIn: true},
			{ID: "builtin-089", Text: "Apresente um dilema que você realmente enfrentou e pergunte o que as pessoas fariam.", Example: "Cenário: seu maior cliente — 40% da receita — pede uma função que só ele quer, ou vai embora. Fazer e ficar dependente, ou perder o cliente e manter o foco? O que você faria? O que a gente fez: [resposta nos comentários]. Conto a história toda se isso repercutir.", Category: promptCategoryEngageStart, IsBuiltIn: true},
			{ID: "builtin-090", Text: "Agradeça a alguém que te ajudou. A pessoa vai interagir e a rede dela vai ver.", Example: "Um agradecimento à Maria, nossa primeira cliente, que ficou com a gente por todo beta cheio de bugs e ainda nos mandou 11 páginas de sugestões — de graça, por gentileza. Chegamos a 1.000 clientes porque alguém acreditou antes de fazer sentido. Obrigado. É isso que “apoiador desde o início” quer dizer de verdade.", Category: promptCategoryEngageStart, IsBuiltIn: true},
		},
	}
}

func (h *PromptHandler) seedBuiltInPrompts(ctx context.Context) error {
	h.seedMu.Lock()
	defer h.seedMu.Unlock()

	if h.seeded {
		return nil
	}

	now := time.Now().UTC()
	prompts := make([]models.Prompt, len(h.builtinPrompts))
	copy(prompts, h.builtinPrompts)
	for index := range prompts {
		prompts[index].CreatedAt = now
	}
	if len(prompts) > 0 {
		if _, err := h.db.NewInsert().
			Model(&prompts).
			On("CONFLICT (id) DO UPDATE SET text = EXCLUDED.text, example = EXCLUDED.example, category = EXCLUDED.category").
			Exec(ctx); err != nil {
			return err
		}
	}

	h.seeded = true
	return nil
}

func (h *PromptHandler) checkWorkspaceAccess(ctx context.Context, workspaceID, userID string) error {
	allowed, err := workspaceReadAllowed(ctx, h.db, workspaceID, userID)
	if err != nil {
		return huma.Error500InternalServerError(errValidateWorkspaceAccess)
	}
	if !allowed {
		return huma.Error403Forbidden(errWorkspaceAccessDenied)
	}
	return nil
}

func (h *PromptHandler) checkWorkspaceEditAccess(ctx context.Context, workspaceID, userID string) error {
	allowed, err := workspaceEditAllowed(ctx, h.db, workspaceID, userID)
	if err != nil {
		return huma.Error500InternalServerError(errValidateWorkspaceAccess)
	}
	if !allowed {
		return huma.Error403Forbidden("workspace editor role required")
	}
	return nil
}

func (h *PromptHandler) promptReadScope(
	ctx context.Context,
	userID,
	requestedWorkspaceID string,
) (string, bool, error) {
	if requestedWorkspaceID != "" {
		if err := h.checkWorkspaceAccess(ctx, requestedWorkspaceID, userID); err != nil {
			return "", false, err
		}
		return requestedWorkspaceID, false, nil
	}
	scopedWorkspaceID := middleware.GetWorkspaceID(ctx)
	if scopedWorkspaceID != "" {
		if err := h.checkWorkspaceAccess(ctx, scopedWorkspaceID, userID); err != nil {
			return "", false, err
		}
		return scopedWorkspaceID, false, nil
	}
	return "", true, nil
}

func promptReadQuery(
	query *bun.SelectQuery,
	workspaceID string,
	includePersonal bool,
	userID string,
) *bun.SelectQuery {
	if includePersonal {
		return query.Where("(is_built_in = ? OR (COALESCE(workspace_id, '') = '' AND user_id = ?))", true, userID)
	}
	return query.Where("(is_built_in = ? OR workspace_id = ?)", true, workspaceID)
}

type PromptResponse struct {
	ID          string `json:"id" doc:"Prompt ID"`
	WorkspaceID string `json:"workspace_id,omitempty" doc:"Workspace ID (if custom)"`
	UserID      string `json:"user_id,omitempty" doc:"User ID (if custom)"`
	Text        string `json:"text" doc:"Prompt text"`
	Example     string `json:"example" doc:"Full example post for the prompt (may be empty)"`
	Category    string `json:"category" doc:"Prompt category"`
	IsBuiltIn   bool   `json:"is_built_in" doc:"Whether this is a built-in prompt"`
	CreatedAt   string `json:"created_at" doc:"Creation time (ISO 8601)"`
}

type ListPromptsInput struct {
	WorkspaceID string `query:"workspace_id" doc:"Filter by workspace ID"`
	Category    string `query:"category" doc:"Filter by category"`
}

type ListPromptsOutput struct {
	Body []PromptResponse
}

func (h *PromptHandler) ListPrompts(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "list-prompts",
		Method:      http.MethodGet,
		Path:        "/prompts",
		Summary:     "List writing prompts",
		Tags:        []string{tagPrompts},
		Middlewares: huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
		Errors:      []int{403, 500},
	}, func(ctx context.Context, input *ListPromptsInput) (*ListPromptsOutput, error) {
		userID := middleware.GetUserID(ctx)

		// Seed built-in prompts on first request
		if err := h.seedBuiltInPrompts(ctx); err != nil {
			return nil, huma.Error500InternalServerError("failed to seed prompts")
		}

		var prompts []models.Prompt
		query := h.db.NewSelect().Model(&prompts)

		workspaceID, includePersonal, err := h.promptReadScope(ctx, userID, input.WorkspaceID)
		if err != nil {
			return nil, err
		}
		query = promptReadQuery(query, workspaceID, includePersonal, userID)

		if input.Category != "" {
			query = query.Where("category = ?", input.Category)
		}

		query = query.Order("is_built_in DESC", "category ASC", "created_at DESC")

		if err := query.Scan(ctx); err != nil {
			return nil, huma.Error500InternalServerError("failed to fetch prompts")
		}

		resp := make([]PromptResponse, len(prompts))
		for i, p := range prompts {
			resp[i] = PromptResponse{
				ID:          p.ID,
				WorkspaceID: p.WorkspaceID,
				UserID:      p.UserID,
				Text:        p.Text,
				Example:     p.Example,
				Category:    p.Category,
				IsBuiltIn:   p.IsBuiltIn,
				CreatedAt:   p.CreatedAt.Format(time.RFC3339),
			}
		}

		return &ListPromptsOutput{Body: resp}, nil
	})
}

type CreatePromptInput struct {
	Body struct {
		WorkspaceID string `json:"workspace_id,omitempty" doc:"Workspace ID (for workspace prompt)"`
		Text        string `json:"text" minLength:"1" maxLength:"500" doc:"Prompt text"`
		Example     string `json:"example" maxLength:"2000" doc:"Full example post for the prompt"`
		Category    string `json:"category" minLength:"1" maxLength:"50" doc:"Prompt category"`
	}
}

type CreatePromptOutput struct {
	Body PromptResponse
}

func (h *PromptHandler) CreatePrompt(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "create-prompt",
		Method:      http.MethodPost,
		Path:        "/prompts",
		Summary:     "Create a custom writing prompt",
		Tags:        []string{tagPrompts},
		Middlewares: huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
		Errors:      []int{400, 403},
	}, func(ctx context.Context, input *CreatePromptInput) (*CreatePromptOutput, error) {
		userID := middleware.GetUserID(ctx)

		// Verify workspace access if provided
		if input.Body.WorkspaceID != "" {
			if err := h.checkWorkspaceEditAccess(ctx, input.Body.WorkspaceID, userID); err != nil {
				return nil, err
			}
		} else if middleware.GetWorkspaceID(ctx) != "" {
			return nil, huma.Error403Forbidden(errWorkspaceAccessDenied)
		}

		prompt := &models.Prompt{
			ID:          uuid.New().String(),
			WorkspaceID: input.Body.WorkspaceID,
			UserID:      userID,
			Text:        input.Body.Text,
			Example:     input.Body.Example,
			Category:    input.Body.Category,
			IsBuiltIn:   false,
			CreatedAt:   time.Now().UTC(),
		}

		if _, err := h.db.NewInsert().Model(prompt).Exec(ctx); err != nil {
			return nil, huma.Error500InternalServerError("failed to create prompt")
		}

		return &CreatePromptOutput{Body: PromptResponse{
			ID:          prompt.ID,
			WorkspaceID: prompt.WorkspaceID,
			UserID:      prompt.UserID,
			Text:        prompt.Text,
			Example:     prompt.Example,
			Category:    prompt.Category,
			IsBuiltIn:   prompt.IsBuiltIn,
			CreatedAt:   prompt.CreatedAt.Format(time.RFC3339),
		}}, nil
	})
}

type UpdatePromptInput struct {
	PathID string `path:"id" doc:"Prompt ID"`
	Body   struct {
		Text     string `json:"text" minLength:"1" maxLength:"500" doc:"Prompt text"`
		Example  string `json:"example" maxLength:"2000" doc:"Full example post for the prompt"`
		Category string `json:"category" minLength:"1" maxLength:"50" doc:"Prompt category"`
	}
}

type UpdatePromptOutput struct{ Body PromptResponse }

func (h *PromptHandler) UpdatePrompt(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "update-prompt", Method: http.MethodPut, Path: "/prompts/{id}",
		Summary: "Update a custom writing prompt", Tags: []string{tagPrompts},
		Middlewares: huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
		Errors:      []int{400, 403, 404},
	}, func(ctx context.Context, input *UpdatePromptInput) (*UpdatePromptOutput, error) {
		prompt, err := h.promptForUpdate(ctx, input.PathID, middleware.GetUserID(ctx))
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(input.Body.Text) == "" || strings.TrimSpace(input.Body.Category) == "" {
			return nil, huma.Error400BadRequest("prompt text and category must not be blank")
		}
		prompt.Text, prompt.Example, prompt.Category = input.Body.Text, input.Body.Example, input.Body.Category
		result, err := h.db.NewUpdate().Model(prompt).Column("text", "example", "category").WherePK().Exec(ctx)
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to update prompt")
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to update prompt")
		}
		if affected == 0 {
			return nil, huma.Error404NotFound("prompt not found")
		}
		return &UpdatePromptOutput{Body: PromptResponse{
			ID: prompt.ID, WorkspaceID: prompt.WorkspaceID, UserID: prompt.UserID,
			Text: prompt.Text, Example: prompt.Example, Category: prompt.Category,
			IsBuiltIn: prompt.IsBuiltIn, CreatedAt: prompt.CreatedAt.Format(time.RFC3339),
		}}, nil
	})
}

func (h *PromptHandler) promptForUpdate(ctx context.Context, id, userID string) (*models.Prompt, error) {
	var prompt models.Prompt
	if err := h.db.NewSelect().Model(&prompt).Where("id = ?", id).Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, huma.Error404NotFound("prompt not found")
		}
		return nil, huma.Error500InternalServerError("failed to fetch prompt")
	}
	if prompt.IsBuiltIn {
		return nil, huma.Error400BadRequest("cannot update built-in prompts")
	}
	if prompt.WorkspaceID == "" {
		if middleware.GetWorkspaceID(ctx) != "" || prompt.UserID != userID {
			return nil, huma.Error403Forbidden("you do not have permission to update this prompt")
		}
		return &prompt, nil
	}
	if err := h.checkWorkspaceEditAccess(ctx, prompt.WorkspaceID, userID); err != nil {
		return nil, err
	}
	if prompt.UserID == userID {
		return &prompt, nil
	}
	allowed, err := workspaceAdminAllowed(ctx, h.db, prompt.WorkspaceID, userID)
	if err != nil {
		return nil, huma.Error500InternalServerError(errValidateWorkspaceAccess)
	}
	if !allowed {
		return nil, huma.Error403Forbidden("you do not have permission to update this prompt")
	}
	return &prompt, nil
}

type DeletePromptInput struct {
	PathID string `path:"id" doc:"Prompt ID"`
}

type DeletePromptOutput struct {
	Body struct {
		Message string `json:"message" doc:"Success message"`
	}
}

func (h *PromptHandler) DeletePrompt(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "delete-prompt",
		Method:      http.MethodDelete,
		Path:        "/prompts/{id}",
		Summary:     "Delete a custom prompt",
		Tags:        []string{tagPrompts},
		Middlewares: huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
		Errors:      []int{400, 403, 404},
	}, func(ctx context.Context, input *DeletePromptInput) (*DeletePromptOutput, error) {
		userID := middleware.GetUserID(ctx)

		var prompt models.Prompt
		err := h.db.NewSelect().
			Model(&prompt).
			Where("id = ?", input.PathID).
			Scan(ctx)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil, huma.Error404NotFound("prompt not found")
			}
			return nil, huma.Error500InternalServerError("failed to fetch prompt")
		}

		// Cannot delete built-in prompts
		if prompt.IsBuiltIn {
			return nil, huma.Error400BadRequest("cannot delete built-in prompts")
		}
		if prompt.WorkspaceID == "" && middleware.GetWorkspaceID(ctx) != "" {
			return nil, huma.Error403Forbidden("you do not have permission to delete this prompt")
		}
		if prompt.WorkspaceID != "" {
			if err := h.checkWorkspaceEditAccess(ctx, prompt.WorkspaceID, userID); err != nil {
				return nil, err
			}
		}

		// Verify ownership
		if prompt.UserID != userID {
			// Check if workspace admin
			if prompt.WorkspaceID != "" {
				allowed, err := workspaceAdminAllowed(ctx, h.db, prompt.WorkspaceID, userID)
				if err != nil || !allowed {
					return nil, huma.Error403Forbidden("you do not have permission to delete this prompt")
				}
			} else {
				return nil, huma.Error403Forbidden("you do not have permission to delete this prompt")
			}
		}

		if _, err := h.db.NewDelete().Model(&prompt).Where("id = ?", input.PathID).Exec(ctx); err != nil {
			return nil, huma.Error500InternalServerError("failed to delete prompt")
		}

		return &DeletePromptOutput{Body: struct {
			Message string `json:"message" doc:"Success message"`
		}{Message: "prompt deleted successfully"}}, nil
	})
}

type GetRandomPromptInput struct {
	WorkspaceID string `query:"workspace_id" doc:"Filter by workspace ID"`
	Category    string `query:"category" doc:"Filter by category"`
}

type GetRandomPromptOutput struct {
	Body *PromptResponse
}

func (h *PromptHandler) GetRandomPrompt(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-random-prompt",
		Method:      http.MethodGet,
		Path:        "/prompts/random",
		Summary:     "Get a random writing prompt",
		Tags:        []string{tagPrompts},
		Middlewares: huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
		Errors:      []int{403, 500},
	}, func(ctx context.Context, input *GetRandomPromptInput) (*GetRandomPromptOutput, error) {
		userID := middleware.GetUserID(ctx)

		// Seed built-in prompts on first request
		if err := h.seedBuiltInPrompts(ctx); err != nil {
			return nil, huma.Error500InternalServerError("failed to seed prompts")
		}

		var prompt models.Prompt
		query := h.db.NewSelect().
			Model(&prompt).
			OrderExpr("RANDOM()")

		workspaceID, includePersonal, err := h.promptReadScope(ctx, userID, input.WorkspaceID)
		if err != nil {
			return nil, err
		}
		query = promptReadQuery(query, workspaceID, includePersonal, userID)

		if input.Category != "" {
			query = query.Where("category = ?", input.Category)
		}

		if err := query.Limit(1).Scan(ctx); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return &GetRandomPromptOutput{Body: nil}, nil
			}
			return nil, huma.Error500InternalServerError("failed to fetch prompt")
		}

		return &GetRandomPromptOutput{Body: &PromptResponse{
			ID:          prompt.ID,
			WorkspaceID: prompt.WorkspaceID,
			UserID:      prompt.UserID,
			Text:        prompt.Text,
			Example:     prompt.Example,
			Category:    prompt.Category,
			IsBuiltIn:   prompt.IsBuiltIn,
			CreatedAt:   prompt.CreatedAt.Format(time.RFC3339),
		}}, nil
	})
}

type GetPromptCategoriesOutput struct {
	Body struct {
		Categories []string `json:"categories" doc:"Available prompt categories"`
	}
}

func (h *PromptHandler) GetCategories(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-prompt-categories",
		Method:      http.MethodGet,
		Path:        "/prompts/categories",
		Summary:     "Get available prompt categories",
		Tags:        []string{tagPrompts},
		Middlewares: huma.Middlewares{middleware.AuthMiddleware(api, h.auth)},
	}, func(ctx context.Context, _ *struct{}) (*GetPromptCategoriesOutput, error) {
		// Seed built-in prompts on first request
		if err := h.seedBuiltInPrompts(ctx); err != nil {
			return nil, huma.Error500InternalServerError("failed to seed prompts")
		}

		var categories []string
		err := h.db.NewSelect().
			Model((*models.Prompt)(nil)).
			ColumnExpr("DISTINCT category AS category").
			Where("is_built_in = ?", true).
			Scan(ctx, &categories)
		if err != nil {
			return nil, huma.Error500InternalServerError("failed to fetch categories")
		}

		return &GetPromptCategoriesOutput{Body: struct {
			Categories []string `json:"categories" doc:"Available prompt categories"`
		}{Categories: categories}}, nil
	})
}
