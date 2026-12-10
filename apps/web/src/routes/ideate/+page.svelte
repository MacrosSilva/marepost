<script lang="ts">
	import { tick, untrack } from 'svelte';
	import { fly, fade } from 'svelte/transition';
	import { cubicOut } from 'svelte/easing';
	import { goto } from '$app/navigation';
	import { createStore, del, get, set } from 'idb-keyval';
	import { appBranding } from '$lib/app-branding.svelte';
	import { workspaceCtx } from '$lib/stores/workspace.svelte';
	import { resolveAppPath } from '$lib/app-path';
	import { applyAPIRequestHeaders } from '$lib/api/client';
	import { storeToolDraft } from '$lib/composer/tool-draft-storage';
	import { ThemeIcon } from '$lib/themes/icons';
	import { z } from 'zod';

	const formatSchema = z.enum(['retrato', 'quadrado', 'story']);
	const messageSchema = z.object({
		role: z.enum(['user', 'assistant']),
		content: z.string(),
		error: z.boolean().optional()
	});
	const savedSchema = z.object({
		messages: z.array(messageSchema).catch([]),
		caption: z.string().catch(''),
		imagePrompt: z.string().catch(''),
		format: formatSchema.catch('retrato')
	});
	const statusSchema = z.object({ text_available: z.boolean(), image_available: z.boolean() });
	const replySchema = z.object({
		reply: z.string(),
		caption: z.string(),
		image_prompt: z.string(),
		generate_image: z.boolean()
	});
	const imageSchema = z.object({ image_png: z.string().min(1) });
	const problemSchema = z.object({ detail: z.string().optional(), title: z.string().optional() });
	type Message = z.infer<typeof messageSchema>;
	type Format = z.infer<typeof formatSchema>;
	type Saved = z.infer<typeof savedSchema>;

	const FORMATS: { id: Format; label: string; hint: string }[] = [
		{ id: 'retrato', label: 'Feed 4:5', hint: 'Retrato, o melhor para o feed' },
		{ id: 'quadrado', label: 'Quadrado', hint: '1:1' },
		{ id: 'story', label: 'Story 9:16', hint: 'Stories e Reels' }
	];
	const STARTERS = [
		'Quero um post contando sobre um projeto meu',
		'Uma dica rápida de programação para iniciantes',
		'Bastidores do meu dia como dev'
	];
	const MAX_HISTORY = 30;

	const workspaceId = $derived(workspaceCtx.currentWorkspace?.id ?? '');
	const canEdit = $derived(workspaceCtx.currentWorkspace?.can_edit ?? false);

	let messages = $state<Message[]>([]);
	let caption = $state('');
	let imagePrompt = $state('');
	let format = $state<Format>('retrato');
	let draft = $state('');
	let thinking = $state(false);
	let drawing = $state(false);
	let opening = $state(false);
	let imageURL = $state('');
	let imageBlob: Blob | null = null;
	let textAvailable = $state(true);
	let imageAvailable = $state(true);
	let notice = $state('');
	let showPrompt = $state(false);
	let loadedFor = '';
	let thread: HTMLElement | undefined = $state();
	let input: HTMLTextAreaElement | undefined = $state();

	let imageStore: ReturnType<typeof createStore> | undefined;
	const images = () => (imageStore ??= createStore('marepost-ideias', 'imagens'));
	const storageKey = (workspace: string) => `marepost:ideias:${workspace}`;

	$effect(() => {
		const workspace = workspaceId;
		if (!workspace || loadedFor === workspace) return;
		untrack(() => {
			if (!canEdit) {
				void goto(resolveAppPath('/publications'), { replaceState: true });
				return;
			}
			loadedFor = workspace;
			void restore(workspace);
			void loadStatus(workspace);
		});
	});

	async function restore(workspace: string) {
		try {
			const raw = localStorage.getItem(storageKey(workspace));
			const parsed = savedSchema.safeParse(raw ? JSON.parse(raw) : {});
			const saved: Saved = parsed.success
				? parsed.data
				: { messages: [], caption: '', imagePrompt: '', format: 'retrato' };
			messages = saved.messages.slice(-MAX_HISTORY);
			caption = saved.caption;
			imagePrompt = saved.imagePrompt;
			format = saved.format;
			const blob = await get<Blob>(workspace, images());
			if (blob instanceof Blob) showImage(blob);
		} catch {
			messages = [];
		}
		await scrollToEnd();
	}

	function persist() {
		if (!workspaceId) return;
		const saved: Saved = {
			messages: messages.filter((m) => !m.error).slice(-MAX_HISTORY),
			caption,
			imagePrompt,
			format
		};
		try {
			localStorage.setItem(storageKey(workspaceId), JSON.stringify(saved));
		} catch {
			/* armazenamento cheio: a conversa segue só nesta aba */
		}
	}

	function showImage(blob: Blob) {
		if (imageURL) URL.revokeObjectURL(imageURL);
		imageBlob = blob;
		imageURL = URL.createObjectURL(blob);
	}

	async function api<T>(path: string, schema: z.ZodType<T>, init?: RequestInit): Promise<T> {
		const headers = applyAPIRequestHeaders(new Headers(init?.headers));
		if (init?.body) headers.set('Content-Type', 'application/json');
		const response = await fetch(`/api/v1${path}`, { ...init, headers, credentials: 'include' });
		const body = await response.json().catch(() => ({}));
		if (!response.ok) {
			const problem = problemSchema.safeParse(body);
			const detail = problem.success ? problem.data.detail || problem.data.title : '';
			throw new Error(detail || `Erro ${response.status}`);
		}
		const parsed = schema.safeParse(body);
		if (!parsed.success) throw new Error('O servidor respondeu num formato inesperado.');
		return parsed.data;
	}

	async function loadStatus(workspace: string) {
		try {
			const status = await api(
				`/ideas-chat/status?workspace_id=${encodeURIComponent(workspace)}`,
				statusSchema
			);
			textAvailable = status.text_available;
			imageAvailable = status.image_available;
		} catch {
			/* sem status: tenta mesmo assim e mostra o erro na conversa */
		}
	}

	async function scrollToEnd() {
		await tick();
		thread?.scrollTo({ top: thread.scrollHeight, behavior: 'smooth' });
	}

	async function send(text = draft) {
		const content = text.trim();
		if (!content || thinking || !workspaceId) return;
		draft = '';
		notice = '';
		messages = [...messages.filter((m) => !m.error), { role: 'user', content }];
		persist();
		thinking = true;
		await scrollToEnd();
		try {
			const result = await api('/ideas-chat/reply', replySchema, {
				method: 'POST',
				body: JSON.stringify({
					workspace_id: workspaceId,
					messages: messages.slice(-MAX_HISTORY).map(({ role, content }) => ({ role, content })),
					caption,
					image_prompt: imagePrompt
				})
			});
			messages = [...messages, { role: 'assistant', content: result.reply }];
			if (result.caption) caption = result.caption;
			if (result.image_prompt) imagePrompt = result.image_prompt;
			persist();
			const firstImage = !imageURL && !!imagePrompt;
			if ((result.generate_image || firstImage) && imageAvailable) void draw();
		} catch (error) {
			messages = [
				...messages,
				{
					role: 'assistant',
					content: errorText(error instanceof Error ? error.message : ''),
					error: true
				}
			];
		} finally {
			thinking = false;
			await scrollToEnd();
			input?.focus();
		}
	}

	async function draw() {
		if (drawing || !imagePrompt.trim() || !workspaceId) return;
		drawing = true;
		notice = '';
		try {
			const result = await api('/ideas-chat/image', imageSchema, {
				method: 'POST',
				body: JSON.stringify({ workspace_id: workspaceId, prompt: imagePrompt, format })
			});
			const bytes = Uint8Array.from(atob(result.image_png), (c) => c.charCodeAt(0));
			const blob = new Blob([bytes], { type: 'image/png' });
			showImage(blob);
			await set(workspaceId, blob, images());
		} catch (error) {
			notice = errorText(error instanceof Error ? error.message : '');
		} finally {
			drawing = false;
		}
	}

	function errorText(text: string) {
		return text || 'Algo deu errado. Tente de novo.';
	}

	async function createPost() {
		if (!caption.trim() || opening) return;
		opening = true;
		try {
			const token = crypto.randomUUID();
			const files = imageBlob
				? [
						{
							file: new File([imageBlob], `marepost-ideia-${Date.now()}.png`, {
								type: 'image/png'
							}),
							alt: ''
						}
					]
				: [];
			await storeToolDraft(token, { version: 1, parts: [caption.trim()], link: '', files });
			await goto(resolveAppPath(`/?tool_draft=${encodeURIComponent(token)}`));
		} catch (error) {
			notice = errorText(error instanceof Error ? error.message : '');
		} finally {
			opening = false;
		}
	}

	async function restart() {
		messages = [];
		caption = '';
		imagePrompt = '';
		notice = '';
		if (imageURL) URL.revokeObjectURL(imageURL);
		imageURL = '';
		imageBlob = null;
		if (workspaceId) {
			localStorage.removeItem(storageKey(workspaceId));
			await del(workspaceId, images());
		}
		input?.focus();
	}

	function onKey(event: KeyboardEvent) {
		if (event.key === 'Enter' && !event.shiftKey && !event.isComposing) {
			event.preventDefault();
			void send();
		}
	}

	function setFormat(next: Format) {
		if (format === next) return;
		format = next;
		persist();
		if (imageURL && imagePrompt) void draw();
	}
</script>

<svelte:head>
	<title>Ideias — {appBranding.profile.display_name}</title>
</svelte:head>

<div class="ideias" data-slot="page-container" data-theme-content>
	<section class="chat" aria-label="Conversa com a IA">
		<header class="chat-head">
			<div class="min-w-0">
				<h1>Ideias</h1>
				<p>Converse com a IA para montar o post. Peça ajustes no texto e na imagem.</p>
			</div>
			{#if messages.length}
				<button type="button" class="ghost" onclick={restart} title="Começar outro post">
					<ThemeIcon role="refresh" class="size-4" />
					<span>Novo post</span>
				</button>
			{/if}
		</header>

		{#if !textAvailable}
			<p class="banner" role="alert">
				A IA de texto não está configurada no servidor (OPENPOST_AI_BASE_URL).
			</p>
		{/if}

		<div class="thread" bind:this={thread} aria-live="polite">
			{#if !messages.length}
				<div class="empty" in:fade={{ duration: 200 }}>
					<span class="empty-icon"><ThemeIcon role="sparkles" class="size-6" /></span>
					<h2>Sobre o que vai ser o post?</h2>
					<p>
						Conte a ideia do seu jeito. Depois é só pedir: "mais curto", "fundo escuro", "tira as
						hashtags".
					</p>
					<div class="starters">
						{#each STARTERS as starter (starter)}
							<button type="button" onclick={() => send(starter)}>{starter}</button>
						{/each}
					</div>
				</div>
			{/if}
			{#each messages as message, index (index)}
				<div
					class="bubble {message.role}"
					class:error={message.error}
					in:fly={{ y: 8, duration: 260, easing: cubicOut }}
				>
					{message.content}
				</div>
			{/each}
			{#if thinking}
				<div
					class="bubble assistant typing"
					in:fade={{ duration: 150 }}
					aria-label="A IA está escrevendo"
				>
					<span></span><span></span><span></span>
				</div>
			{/if}
		</div>

		<form
			class="composer"
			onsubmit={(event) => {
				event.preventDefault();
				void send();
			}}
		>
			<textarea
				bind:this={input}
				bind:value={draft}
				onkeydown={onKey}
				rows="2"
				maxlength="4000"
				placeholder={messages.length
					? 'Peça um ajuste… (Enter envia, Shift+Enter quebra linha)'
					: 'Descreva a ideia do post…'}
				disabled={!textAvailable}></textarea>
			<button
				type="submit"
				class="send"
				disabled={!draft.trim() || thinking || !textAvailable}
				aria-label="Enviar"
			>
				<ThemeIcon role="arrow-right" class="size-5" />
			</button>
		</form>
	</section>

	<aside class="preview" aria-label="Prévia do post">
		<div class="formats" role="group" aria-label="Formato da imagem">
			{#each FORMATS as option (option.id)}
				<button
					type="button"
					class:active={format === option.id}
					title={option.hint}
					onclick={() => setFormat(option.id)}
					disabled={drawing}>{option.label}</button
				>
			{/each}
		</div>

		<div class="frame {format}" class:busy={drawing}>
			{#if imageURL}
				<img src={imageURL} alt="Imagem gerada para o post" />
			{:else}
				<div class="frame-empty">
					<ThemeIcon role="image" class="size-7" />
					<span>
						{#if !imageAvailable}
							Gerador de imagens desligado (OPENPOST_LOCAL_IMAGE_URL)
						{:else}
							A imagem aparece aqui
						{/if}
					</span>
				</div>
			{/if}
			{#if drawing}
				<div class="drawing" transition:fade={{ duration: 150 }}>
					<span class="spinner"></span>
					<span>Desenhando… (a primeira leva cerca de 1 min)</span>
				</div>
			{/if}
		</div>

		<div class="row">
			<button
				type="button"
				class="ghost"
				onclick={draw}
				disabled={!imagePrompt.trim() || drawing || !imageAvailable}
			>
				<ThemeIcon role="refresh" class="size-4" />
				<span>{imageURL ? 'Outra versão' : 'Gerar imagem'}</span>
			</button>
			<button
				type="button"
				class="ghost"
				onclick={() => (showPrompt = !showPrompt)}
				disabled={!imagePrompt}
			>
				<ThemeIcon role="edit" class="size-4" />
				<span>Descrição da imagem</span>
			</button>
		</div>
		{#if showPrompt}
			<label class="field" transition:fade={{ duration: 120 }}>
				<span>Descrição usada pelo gerador (em inglês)</span>
				<textarea bind:value={imagePrompt} onchange={persist} rows="4" maxlength="2000"></textarea>
			</label>
		{/if}

		<label class="field">
			<span>Legenda</span>
			<textarea
				bind:value={caption}
				onchange={persist}
				rows="9"
				maxlength="6000"
				placeholder="A legenda aparece aqui e você pode editar à vontade."></textarea>
		</label>

		{#if notice}
			<p class="banner" role="alert">{notice}</p>
		{/if}

		<button
			type="button"
			class="primary"
			onclick={createPost}
			disabled={!caption.trim() || opening}
		>
			<ThemeIcon role="compose" class="size-4" />
			<span>{opening ? 'Abrindo…' : 'Criar post com isto'}</span>
		</button>
	</aside>
</div>

<style>
	.ideias {
		--ideias-deep: oklch(0.27 0.045 172);
		--ideias-glass: color-mix(in oklch, var(--card) 86%, transparent);
		display: grid;
		gap: 1.25rem;
		grid-template-columns: minmax(0, 1fr);
		padding-inline: clamp(0.75rem, 2vw, 1.5rem);
		padding-block: 0.5rem 1.5rem;
	}
	@media (min-width: 64rem) {
		.ideias {
			grid-template-columns: minmax(0, 1fr) minmax(20rem, 26rem);
			height: calc(100dvh - 5.5rem);
		}
	}
	.chat,
	.preview {
		display: flex;
		min-height: 0;
		flex-direction: column;
		gap: 0.9rem;
		border-radius: 1.5rem;
		background: var(--ideias-glass);
		box-shadow:
			0 1px 2px color-mix(in oklch, var(--foreground) 5%, transparent),
			0 18px 40px -26px color-mix(in oklch, var(--ideias-deep) 45%, transparent);
		padding: 1.1rem 1.2rem;
	}
	.chat {
		min-height: 70dvh;
	}
	@media (min-width: 64rem) {
		.chat {
			min-height: 0;
		}
		.preview {
			overflow-y: auto;
		}
	}
	.chat-head {
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: 0.75rem;
	}
	.chat-head h1 {
		font-size: 1.35rem;
		font-weight: 600;
		letter-spacing: -0.02em;
	}
	.chat-head p {
		color: var(--muted-foreground);
		font-size: 0.875rem;
	}

	.thread {
		display: flex;
		flex: 1;
		min-height: 0;
		flex-direction: column;
		gap: 0.6rem;
		overflow-y: auto;
		padding: 0.25rem 0.1rem;
		scroll-behavior: smooth;
	}
	.bubble {
		max-width: min(36rem, 88%);
		border-radius: 1.1rem;
		padding: 0.65rem 0.9rem;
		font-size: 0.925rem;
		line-height: 1.45;
		white-space: pre-wrap;
		overflow-wrap: anywhere;
	}
	.bubble.user {
		align-self: flex-end;
		border-bottom-right-radius: 0.35rem;
		background: var(--primary);
		color: var(--primary-foreground);
	}
	.bubble.assistant {
		align-self: flex-start;
		border-bottom-left-radius: 0.35rem;
		background: color-mix(in oklch, var(--muted) 85%, transparent);
	}
	.bubble.error {
		background: color-mix(in oklch, var(--destructive) 14%, var(--card));
		color: var(--foreground);
	}
	.typing {
		display: flex;
		gap: 0.3rem;
		padding-block: 0.85rem;
	}
	.typing span {
		width: 0.45rem;
		height: 0.45rem;
		border-radius: 999px;
		background: var(--muted-foreground);
		animation: pulse 1.1s infinite ease-in-out;
	}
	.typing span:nth-child(2) {
		animation-delay: 0.15s;
	}
	.typing span:nth-child(3) {
		animation-delay: 0.3s;
	}
	@keyframes pulse {
		0%,
		80%,
		100% {
			opacity: 0.25;
			transform: translateY(0);
		}
		40% {
			opacity: 1;
			transform: translateY(-3px);
		}
	}

	.empty {
		display: flex;
		margin: auto;
		max-width: 30rem;
		flex-direction: column;
		align-items: center;
		gap: 0.5rem;
		text-align: center;
	}
	.empty h2 {
		font-size: 1.15rem;
		font-weight: 600;
	}
	.empty p {
		color: var(--muted-foreground);
		font-size: 0.875rem;
	}
	.empty-icon {
		display: grid;
		place-items: center;
		width: 3rem;
		height: 3rem;
		border-radius: 1rem;
		background: color-mix(in oklch, var(--primary) 16%, transparent);
		color: var(--primary);
	}
	.starters {
		display: flex;
		flex-wrap: wrap;
		justify-content: center;
		gap: 0.5rem;
		margin-top: 0.5rem;
	}
	.starters button {
		border: 1px solid var(--border);
		border-radius: 999px;
		padding: 0.4rem 0.85rem;
		font-size: 0.825rem;
		transition: background 160ms;
	}
	.starters button:hover {
		background: var(--accent);
	}

	.composer {
		display: flex;
		align-items: flex-end;
		gap: 0.5rem;
		border: 1px solid var(--border);
		border-radius: 1.25rem;
		background: var(--background);
		padding: 0.45rem 0.45rem 0.45rem 0.9rem;
	}
	.composer:focus-within {
		outline: 2px solid var(--ring);
		outline-offset: 1px;
	}
	.composer textarea {
		flex: 1;
		resize: none;
		border: 0;
		background: transparent;
		padding-block: 0.4rem;
		font-size: 0.925rem;
		outline: none;
		max-height: 10rem;
	}
	.send {
		display: grid;
		place-items: center;
		width: 2.5rem;
		height: 2.5rem;
		flex-shrink: 0;
		border-radius: 999px;
		background: var(--primary);
		color: var(--primary-foreground);
		transition:
			transform 160ms,
			opacity 160ms;
	}
	.send:disabled {
		opacity: 0.4;
	}
	.send:not(:disabled):hover {
		transform: scale(1.06);
	}

	.formats {
		display: flex;
		gap: 0.25rem;
		border-radius: 999px;
		background: color-mix(in oklch, var(--muted) 80%, transparent);
		padding: 0.25rem;
	}
	.formats button {
		flex: 1;
		border-radius: 999px;
		padding: 0.35rem 0.5rem;
		font-size: 0.8rem;
		font-weight: 500;
		color: var(--muted-foreground);
		transition: background 160ms;
	}
	.formats button.active {
		background: var(--card);
		color: var(--foreground);
		box-shadow: 0 1px 3px color-mix(in oklch, var(--foreground) 12%, transparent);
	}
	.frame {
		position: relative;
		width: 100%;
		margin-inline: auto;
		overflow: hidden;
		border-radius: 1rem;
		background: color-mix(in oklch, var(--muted) 70%, transparent);
	}
	.frame.retrato {
		aspect-ratio: 896 / 1152;
	}
	.frame.quadrado {
		aspect-ratio: 1;
	}
	.frame.story {
		aspect-ratio: 768 / 1344;
		max-width: 17rem;
	}
	.frame img {
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	.frame.busy img {
		filter: blur(3px) saturate(0.7);
	}
	.frame-empty,
	.drawing {
		position: absolute;
		inset: 0;
		display: flex;
		flex-direction: column;
		align-items: center;
		justify-content: center;
		gap: 0.6rem;
		padding: 1rem;
		text-align: center;
		color: var(--muted-foreground);
		font-size: 0.85rem;
	}
	.drawing {
		background: color-mix(in oklch, var(--card) 55%, transparent);
		color: var(--foreground);
	}
	.spinner {
		width: 1.75rem;
		height: 1.75rem;
		border-radius: 999px;
		border: 3px solid color-mix(in oklch, var(--primary) 25%, transparent);
		border-top-color: var(--primary);
		animation: spin 0.8s linear infinite;
	}
	@keyframes spin {
		to {
			transform: rotate(360deg);
		}
	}

	.row {
		display: flex;
		flex-wrap: wrap;
		gap: 0.5rem;
	}
	.ghost {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		border: 1px solid var(--border);
		border-radius: 999px;
		padding: 0.4rem 0.8rem;
		font-size: 0.825rem;
		white-space: nowrap;
		transition: background 160ms;
	}
	.ghost:not(:disabled):hover {
		background: var(--accent);
	}
	.ghost:disabled {
		opacity: 0.45;
	}
	.field {
		display: flex;
		flex-direction: column;
		gap: 0.35rem;
		font-size: 0.8rem;
		font-weight: 500;
		color: var(--muted-foreground);
	}
	.field textarea {
		resize: vertical;
		border: 1px solid var(--border);
		border-radius: 0.9rem;
		background: var(--background);
		padding: 0.6rem 0.75rem;
		font-size: 0.9rem;
		font-weight: 400;
		line-height: 1.45;
		color: var(--foreground);
	}
	.field textarea:focus {
		outline: 2px solid var(--ring);
		outline-offset: 1px;
	}
	.banner {
		border-radius: 0.9rem;
		background: color-mix(in oklch, var(--destructive) 12%, transparent);
		padding: 0.6rem 0.8rem;
		font-size: 0.85rem;
	}
	.primary {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: 0.5rem;
		border-radius: 999px;
		background: var(--primary);
		color: var(--primary-foreground);
		padding: 0.75rem 1rem;
		font-weight: 600;
		transition:
			transform 160ms,
			opacity 160ms;
	}
	.primary:disabled {
		opacity: 0.45;
	}
	.primary:not(:disabled):hover {
		transform: translateY(-1px);
	}
	@media (prefers-reduced-motion: reduce) {
		.typing span,
		.spinner {
			animation-duration: 2.4s;
		}
		.thread {
			scroll-behavior: auto;
		}
	}
</style>
