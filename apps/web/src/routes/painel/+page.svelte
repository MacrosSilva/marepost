<script lang="ts">
	import { fly, fade } from 'svelte/transition';
	import { cubicOut } from 'svelte/easing';
	import { Tween } from 'svelte/motion';
	import { resolve } from '$app/paths';
	import { createInfiniteQuery, createQuery } from '@tanstack/svelte-query';
	import {
		analyticsOverviewQueryOptions,
		mediaListQueryOptions,
		notificationInboxQueryOptions,
		promptsQueryOptions,
		schedulingPublicationsQueryOptions,
		workspaceTeamQueryOptions,
		type SchedulingPublication
	} from '@openpost/query-catalog';
	import { appBranding } from '$lib/app-branding.svelte';
	import { auth } from '$lib/stores/auth';
	import { workspaceCtx } from '$lib/stores/workspace.svelte';
	import { schedulingQueryAPI } from '$lib/query/scheduling';
	import { workspaceSettingsQueryAPI } from '$lib/query/workspace-settings';
	import { analyticsQueryAPI } from '$lib/query/analytics';
	import { mediaQueryAPI } from '$lib/query/media';
	import { promptQueryAPI } from '$lib/query/prompts';
	import { notificationQueryAPI } from '$lib/query/notifications';
	import { ThemeIcon } from '$lib/themes/icons';
	import MediaThumbnail from '$lib/components/media-thumbnail.svelte';

	const LOCALE = 'pt-BR';
	const DAY = 86_400_000;

	const workspaceId = $derived(workspaceCtx.currentWorkspace?.id ?? '');
	const canEdit = $derived(workspaceCtx.currentWorkspace?.can_edit ?? false);
	const authState = $derived($auth);
	const firstName = $derived(
		(authState.user?.display_name || authState.user?.email?.split('@')[0] || '').split(/\s+/)[0]
	);

	// ---------- datas ----------
	const now = new Date();
	const today = startOfDay(now);
	let weekOffset = $state(0);
	const weekStart = $derived(addDays(startOfWeek(today), weekOffset * 7));
	const weekDays = $derived(Array.from({ length: 7 }, (_, index) => addDays(weekStart, index)));
	const monthStart = new Date(now.getFullYear(), now.getMonth(), 1);
	const monthEnd = new Date(now.getFullYear(), now.getMonth() + 1, 1);
	const rangeStart = $derived(new Date(Math.min(monthStart.getTime(), weekStart.getTime())));
	const rangeEnd = $derived(
		new Date(Math.max(monthEnd.getTime(), addDays(weekStart, 7).getTime()))
	);

	function startOfDay(value: Date) {
		return new Date(value.getFullYear(), value.getMonth(), value.getDate());
	}
	function startOfWeek(value: Date) {
		const day = (value.getDay() + 6) % 7; // semana começa na segunda
		return addDays(value, -day);
	}
	function addDays(value: Date, days: number) {
		return new Date(value.getFullYear(), value.getMonth(), value.getDate() + days);
	}
	function sameDay(left: Date, right: Date) {
		return startOfDay(left).getTime() === startOfDay(right).getTime();
	}

	// ---------- consultas ----------
	const calendarQuery = createQuery(() =>
		schedulingPublicationsQueryOptions(schedulingQueryAPI, workspaceId, {
			calendarFrom: rangeStart.toISOString(),
			calendarBefore: rangeEnd.toISOString(),
			limit: 200,
			allPages: true
		})
	);
	const draftsQuery = createQuery(() =>
		schedulingPublicationsQueryOptions(schedulingQueryAPI, workspaceId, {
			status: 'draft',
			limit: 8
		})
	);
	const teamQuery = createQuery(() =>
		workspaceTeamQueryOptions(workspaceSettingsQueryAPI, workspaceId)
	);
	const analyticsQuery = createInfiniteQuery(() =>
		analyticsOverviewQueryOptions(analyticsQueryAPI, workspaceId, { days: 7, limit: 10 })
	);
	const mediaQuery = createQuery(() =>
		mediaListQueryOptions(mediaQueryAPI, workspaceId, {
			lifecycle: 'library',
			sort: 'newest',
			limit: 8,
			offset: 0
		})
	);
	const promptsQuery = createQuery(() => promptsQueryOptions(promptQueryAPI, workspaceId, ''));
	const notificationsQuery = createInfiniteQuery(() =>
		notificationInboxQueryOptions(notificationQueryAPI, workspaceId, 30)
	);

	// ---------- dados derivados ----------
	const publications = $derived<SchedulingPublication[]>(calendarQuery.data ?? []);

	function publicationDate(publication: SchedulingPublication) {
		const value = publication.actual_run_at || publication.scheduled_at;
		return value ? new Date(value) : null;
	}

	const monthPublications = $derived(
		publications.filter((publication) => {
			const date = publicationDate(publication);
			return date !== null && date >= monthStart && date < monthEnd;
		})
	);
	const thisWeekStart = startOfWeek(today);
	const weekPublications = $derived(
		publications.filter((publication) => {
			const date = publicationDate(publication);
			return date !== null && date >= thisWeekStart && date < addDays(thisWeekStart, 7);
		})
	);

	let statsPeriod = $state<'month' | 'week'>('month');
	const statsSource = $derived(statsPeriod === 'month' ? monthPublications : weekPublications);
	const publishedCount = $derived(statsSource.filter((item) => item.status === 'published').length);
	const scheduledCount = $derived(
		statsSource.filter((item) => item.status === 'scheduled' || item.status === 'queued').length
	);
	const failedCount = $derived(statsSource.filter((item) => item.status === 'failed').length);
	const statsTotal = $derived(Math.max(1, statsSource.length));

	const weekPublished = $derived(weekPublications.filter((item) => item.status === 'published').length);
	const weekScheduled = $derived(
		weekPublications.filter((item) => item.status === 'scheduled' || item.status === 'queued').length
	);
	const weekFailed = $derived(weekPublications.filter((item) => item.status === 'failed').length);
	const weekTotal = $derived(weekPublications.length);

	function percent(part: number, total: number) {
		return total > 0 ? Math.round((part / total) * 100) : 0;
	}

	const daysWithPosts = $derived(
		new Set(
			publications
				.map((publication) => publicationDate(publication))
				.filter((date): date is Date => date !== null)
				.map((date) => startOfDay(date).getTime())
		)
	);

	const nextPost = $derived(
		publications
			.filter((item) => item.status === 'scheduled' && item.scheduled_at)
			.filter((item) => new Date(item.scheduled_at!).getTime() >= now.getTime())
			.toSorted((left, right) => left.scheduled_at!.localeCompare(right.scheduled_at!))[0]
	);

	const members = $derived(
		(teamQuery.data?.members ?? []).filter((member) => member.status === 'active')
	);
	const invitations = $derived(teamQuery.data?.invitations ?? []);

	const overview = $derived(analyticsQuery.data?.pages?.[0]);
	const engagementSeries = $derived(
		(overview?.trends?.engagement ?? []).slice(-7).map((point) => ({
			date: point.date,
			value: point.value
		}))
	);
	const engagementMax = $derived(Math.max(1, ...engagementSeries.map((point) => point.value)));
	const engagementTotal = $derived(overview?.summary?.engagement?.value ?? 0);
	const engagementDelta = $derived(overview?.summary?.engagement?.delta);

	const media = $derived(mediaQuery.data?.media ?? []);
	const drafts = $derived<SchedulingPublication[]>(draftsQuery.data ?? []);

	const prompts = $derived(promptsQuery.data ?? []);
	const dayIndex = Math.floor(today.getTime() / DAY);
	const promptOfTheDay = $derived(prompts.length ? prompts[dayIndex % prompts.length] : undefined);

	let notificationTab = $state<'all' | 'unread'>('all');
	const notifications = $derived(
		(notificationsQuery.data?.pages ?? []).flatMap((page) => page.items ?? [])
	);
	const unreadCount = $derived(notificationsQuery.data?.pages?.[0]?.unread_count ?? 0);
	const visibleNotifications = $derived(
		(notificationTab === 'unread' ? notifications.filter((item) => !item.read_at) : notifications).slice(
			0,
			5
		)
	);

	// ---------- números animados ----------
	const weekTotalTween = new Tween(0, { duration: 900, easing: cubicOut });
	const publishedTween = new Tween(0, { duration: 900, easing: cubicOut });
	const scheduledTween = new Tween(0, { duration: 900, easing: cubicOut });
	const engagementTween = new Tween(0, { duration: 900, easing: cubicOut });
	$effect(() => {
		weekTotalTween.target = weekTotal;
	});
	$effect(() => {
		publishedTween.target = publishedCount;
		scheduledTween.target = scheduledCount;
	});
	$effect(() => {
		engagementTween.target = engagementTotal;
	});

	// ---------- formatação ----------
	function memberName(email: string) {
		const local = email.split('@')[0] ?? email;
		return local
			.split(/[._-]+/)
			.filter(Boolean)
			.map((part) => part.charAt(0).toLocaleUpperCase(LOCALE) + part.slice(1))
			.join(' ');
	}
	function initials(value: string) {
		const parts = value.split(/\s+/).filter(Boolean);
		return ((parts[0]?.[0] ?? '?') + (parts[1]?.[0] ?? '')).toLocaleUpperCase(LOCALE);
	}
	const roleLabel: Record<string, string> = {
		admin: 'Administrador',
		editor: 'Editor',
		client: 'Cliente',
		viewer: 'Leitor'
	};
	function compact(value: number) {
		return new Intl.NumberFormat(LOCALE, { notation: 'compact', maximumFractionDigits: 1 }).format(
			Math.round(value)
		);
	}
	function pad(value: number) {
		return String(Math.round(value)).padStart(2, '0');
	}
	function monthTitle(value: Date) {
		const text = value.toLocaleDateString(LOCALE, { month: 'long', year: 'numeric' });
		return text.charAt(0).toLocaleUpperCase(LOCALE) + text.slice(1);
	}
	function weekdayShort(value: Date) {
		return value.toLocaleDateString(LOCALE, { weekday: 'short' }).replace('.', '');
	}
	function relativeTime(value: string) {
		const diff = new Date(value).getTime() - Date.now();
		const format = new Intl.RelativeTimeFormat(LOCALE, { numeric: 'auto' });
		const minutes = Math.round(diff / 60_000);
		if (Math.abs(minutes) < 60) return format.format(minutes, 'minute');
		const hours = Math.round(minutes / 60);
		if (Math.abs(hours) < 24) return format.format(hours, 'hour');
		return format.format(Math.round(hours / 24), 'day');
	}
	function slotLabel(value: string) {
		const date = new Date(value);
		const time = date.toLocaleTimeString(LOCALE, { hour: '2-digit', minute: '2-digit' });
		const days = Math.round((startOfDay(date).getTime() - today.getTime()) / DAY);
		if (days === 0) return `Hoje, ${time}`;
		if (days === 1) return `Amanhã, ${time}`;
		return `${date.toLocaleDateString(LOCALE, { weekday: 'long', day: 'numeric', month: 'short' })}, ${time}`;
	}
	function postTitle(publication: SchedulingPublication) {
		return publication.title.trim() || publication.source_text.trim() || 'Post sem título';
	}
	function draftThumb(publication: SchedulingPublication) {
		return publication.media?.[0];
	}

	const enter = (index: number) => ({ y: 18, duration: 520, delay: 60 * index, easing: cubicOut });
</script>

<svelte:head>
	<title>Painel · {appBranding.profile.display_name}</title>
</svelte:head>

<div class="mare-dashboard" data-slot="page-container" data-theme-content>
	<div class="mare-grid">
		<!-- ================= coluna principal ================= -->
		<div class="mare-main">
			<!-- faixa de boas-vindas -->
			<section class="mare-hero" in:fly={enter(0)}>
				<div class="min-w-0">
					<h1 class="mare-hero-title">
						O trabalho é sempre <em>melhor</em> junto
					</h1>
					<p class="mare-hero-text">
						{firstName ? `Olá, ${firstName}. ` : ''}Convide a equipe para planejar, aprovar e
						acompanhar os posts no mesmo lugar.
					</p>
					<a href={resolve('/settings') + '?tab=members'} class="mare-pill-button">
						<ThemeIcon role="add" class="size-4" />
						Adicionar membro
					</a>
				</div>
				<div class="mare-hero-side">
					<div class="mare-avatar-stack" aria-label="Equipe">
						{#each members.slice(0, 4) as member (member.user_id)}
							<span class="mare-avatar" title={member.email}>{initials(memberName(member.email))}</span>
						{/each}
						{#if members.length > 4}
							<span class="mare-avatar mare-avatar-more">+{members.length - 4}</span>
						{/if}
					</div>
					<span class="mare-online">
						<span class="mare-dot"></span>
						{members.length}
						{members.length === 1 ? 'pessoa' : 'pessoas'} na equipe
					</span>
				</div>
			</section>

			<!-- linha de cartões pequenos -->
			<div class="mare-row-3">
				<section class="mare-card" in:fly={enter(1)}>
					<header class="mare-card-head">
						<h2>Membros <span class="mare-chip">{members.length}</span></h2>
						<a href={resolve('/settings') + '?tab=members'} class="mare-icon-link" aria-label="Gerenciar equipe">
							<ThemeIcon role="settings" class="size-4" />
						</a>
					</header>
					<ul class="mare-members">
						{#each members.slice(0, 5) as member (member.user_id)}
							<li>
								<span class="mare-avatar mare-avatar-lg">{initials(memberName(member.email))}</span>
								<span class="mare-member-name">{memberName(member.email)}</span>
								<span class="mare-member-role">{roleLabel[member.role] ?? member.role}</span>
							</li>
						{/each}
						{#each invitations.slice(0, Math.max(0, 5 - members.length)) as invitation, index (index)}
							<li class="opacity-60">
								<span class="mare-avatar mare-avatar-lg mare-avatar-ghost">?</span>
								<span class="mare-member-name">Convite</span>
								<span class="mare-member-role">pendente</span>
							</li>
						{/each}
						{#if members.length === 0 && !teamQuery.isPending}
							<li class="mare-muted">Só você por enquanto.</li>
						{/if}
					</ul>
				</section>

				<section class="mare-card" in:fly={enter(2)}>
					<header class="mare-card-head">
						<h2>Esta semana</h2>
						<a href={resolve('/calendar')} class="mare-icon-link" aria-label="Abrir calendário">
							<ThemeIcon role="chevron-right" class="size-4" />
						</a>
					</header>
					<p class="mare-big">{pad(weekTotalTween.current)}<span class="mare-big-unit">posts</span></p>
					<div class="mare-split-bar" aria-hidden="true">
						<span style="flex:{weekPublished || 0.0001}" class="bg-[var(--chart-1)]"></span>
						<span style="flex:{weekScheduled || 0.0001}" class="bg-[var(--chart-2)]"></span>
						<span style="flex:{weekFailed || 0.0001}" class="bg-[var(--chart-4)]"></span>
						{#if weekTotal === 0}<span style="flex:1" class="bg-[var(--muted)]"></span>{/if}
					</div>
					<ul class="mare-legend">
						<li><i class="bg-[var(--chart-1)]"></i>{percent(weekPublished, weekTotal)}% publicados</li>
						<li><i class="bg-[var(--chart-2)]"></i>{percent(weekScheduled, weekTotal)}% agendados</li>
						<li><i class="bg-[var(--chart-4)]"></i>{percent(weekFailed, weekTotal)}% com falha</li>
					</ul>
				</section>

				<section class="mare-card" in:fly={enter(3)}>
					<header class="mare-card-head">
						<h2>Engajamento</h2>
						<a href={resolve('/analytics')} class="mare-chip mare-chip-link">7 dias</a>
					</header>
					<p class="mare-big">
						{compact(engagementTween.current)}
						{#if engagementDelta !== undefined && engagementDelta !== 0}
							<span class="mare-delta" class:mare-delta-down={engagementDelta < 0}>
								{engagementDelta > 0 ? '+' : ''}{compact(engagementDelta)}
							</span>
						{/if}
					</p>
					<div class="mare-bars" aria-hidden="true">
						{#each engagementSeries.length ? engagementSeries : Array.from({ length: 7 }, () => ({ date: '', value: 0 })) as point, index (index)}
							<span
								class="mare-bar"
								style="--h:{Math.max(6, (point.value / engagementMax) * 100)}%; --d:{index * 70}ms"
								title={point.date ? `${new Date(point.date).toLocaleDateString(LOCALE)}: ${point.value}` : ''}
							></span>
						{/each}
					</div>
				</section>
			</div>

			<!-- estatísticas + próximo post + ideia -->
			<div class="mare-row-2">
				<section class="mare-card" in:fly={enter(4)}>
					<header class="mare-card-head">
						<h2>Estatísticas</h2>
						<div class="mare-toggle" role="tablist" aria-label="Período">
							<button role="tab" aria-selected={statsPeriod === 'week'} onclick={() => (statsPeriod = 'week')}>Semanal</button>
							<button role="tab" aria-selected={statsPeriod === 'month'} onclick={() => (statsPeriod = 'month')}>Mensal</button>
						</div>
					</header>
					<div class="mare-stats">
						<div>
							<p class="mare-huge">{pad(publishedTween.current)}</p>
							<p class="mare-muted">publicados</p>
						</div>
						<div>
							<p class="mare-huge">{pad(scheduledTween.current)}</p>
							<p class="mare-muted">agendados</p>
						</div>
					</div>
					<div class="mare-ticks" aria-hidden="true">
						{#each Array.from({ length: 40 }) as _, index (index)}
							<span
								class:on={index < Math.round((publishedCount / statsTotal) * 40)}
								class:mid={index >= Math.round((publishedCount / statsTotal) * 40) &&
									index < Math.round(((publishedCount + scheduledCount) / statsTotal) * 40)}
								style="--d:{index * 18}ms"
							></span>
						{/each}
					</div>
					<div class="mare-stat-boxes">
						<a href={resolve('/publications')} class="mare-stat-box">
							<ThemeIcon role="publications" class="size-5" />
							<strong>{statsSource.length}</strong>
							<span>no total</span>
						</a>
						<a href={resolve('/publications')} class="mare-stat-box">
							<ThemeIcon role="refresh" class="size-5" />
							<strong>{failedCount}</strong>
							<span>com falha</span>
						</a>
					</div>
				</section>

				<div class="mare-stack">
					<section class="mare-next" in:fly={enter(5)}>
						<span class="mare-next-icon"><ThemeIcon role="time" class="size-4" /></span>
						<div class="min-w-0 flex-1">
							{#if nextPost}
								<p class="mare-next-title">{postTitle(nextPost)}</p>
								<p class="mare-next-time">{slotLabel(nextPost.scheduled_at!)}</p>
							{:else}
								<p class="mare-next-title">Nenhum post agendado</p>
								<p class="mare-next-time">Que tal programar o próximo?</p>
							{/if}
						</div>
						<a
							href={nextPost ? resolve('/publications/[id]', { id: nextPost.id }) : resolve('/')}
							class="mare-next-go"
							aria-label={nextPost ? 'Abrir post' : 'Criar post'}
						>
							<ThemeIcon role={nextPost ? 'chevron-right' : 'add'} class="size-4" />
						</a>
					</section>

					<section class="mare-card mare-idea" in:fly={enter(6)}>
						<p class="mare-eyebrow">Ideia do dia</p>
						<h2 class="mare-idea-title">Solte a criatividade</h2>
						{#if promptOfTheDay}
							<p class="mare-idea-text">{promptOfTheDay.text}</p>
							<p class="mare-muted text-xs">{promptOfTheDay.category}</p>
						{:else}
							<p class="mare-idea-text">Abra os prompts prontos e escolha um ponto de partida.</p>
						{/if}
						<div class="mt-auto flex flex-wrap gap-2 pt-3">
							{#if canEdit}
								<a href={resolve('/')} class="mare-pill-button">
									<ThemeIcon role="compose" class="size-4" />
									Criar post
								</a>
							{/if}
							<a href={resolve('/prompts')} class="mare-ghost-button">Ver prompts</a>
						</div>
					</section>
				</div>
			</div>
		</div>

		<!-- ================= coluna lateral ================= -->
		<aside class="mare-side">
			<section class="mare-calendar" in:fade={{ duration: 500 }}>
				<header class="mare-cal-head">
					<h2>{monthTitle(weekDays[3])}</h2>
					<div class="flex gap-1">
						<button class="mare-round" aria-label="Semana anterior" onclick={() => (weekOffset -= 1)}>
							<ThemeIcon role="chevron-left" class="size-4" />
						</button>
						<button class="mare-round" aria-label="Próxima semana" onclick={() => (weekOffset += 1)}>
							<ThemeIcon role="chevron-right" class="size-4" />
						</button>
					</div>
				</header>
				<a href={resolve('/calendar')} class="mare-week" aria-label="Abrir calendário">
					{#each weekDays as day (day.getTime())}
						<span class="mare-day" class:today={sameDay(day, today)}>
							<small>{weekdayShort(day)}</small>
							<b>{day.getDate()}</b>
							<i class:has={daysWithPosts.has(day.getTime())}></i>
						</span>
					{/each}
				</a>
			</section>

			<section in:fly={{ ...enter(2), x: 18, y: 0 }}>
				<header class="mare-side-head">
					<h2>Últimas mídias</h2>
					<a href={resolve('/media')} class="mare-icon-link" aria-label="Abrir mídias">
						<ThemeIcon role="chevron-right" class="size-4" />
					</a>
				</header>
				{#if media.length}
					<div class="mare-media-row">
						{#each media as item (item.id)}
							<a href={resolve('/media')} class="mare-media-card">
								<div class="mare-media-thumb">
									<MediaThumbnail {item} class="size-full object-cover" />
									{#if item.duration_ms > 0}
										<span class="mare-media-badge">
											{Math.floor(item.duration_ms / 60000)}:{String(Math.round((item.duration_ms % 60000) / 1000)).padStart(2, '0')}
										</span>
									{/if}
								</div>
								<p class="mare-media-name">{item.original_filename || 'Sem nome'}</p>
								<p class="mare-muted text-[11px]">
									{new Date(item.created_at).toLocaleDateString(LOCALE, { day: 'numeric', month: 'short' })}
									· usado {item.usage_count}×
								</p>
							</a>
						{/each}
					</div>
				{:else}
					<p class="mare-empty">Nenhuma mídia enviada ainda.</p>
				{/if}
			</section>

			<section in:fly={{ ...enter(3), x: 18, y: 0 }}>
				<header class="mare-side-head">
					<h2>Notificações {#if unreadCount > 0}<span class="mare-chip">{unreadCount}</span>{/if}</h2>
				</header>
				<div class="mare-tabs" role="tablist">
					<button role="tab" aria-selected={notificationTab === 'all'} onclick={() => (notificationTab = 'all')}>Visão geral</button>
					<button role="tab" aria-selected={notificationTab === 'unread'} onclick={() => (notificationTab = 'unread')}>Não lidas</button>
				</div>
				{#if visibleNotifications.length}
					<ul class="mare-notes">
						{#each visibleNotifications as note (note.id)}
							<li>
								<span class="mare-note-icon"><ThemeIcon role="notification" class="size-4" /></span>
								<div class="min-w-0 flex-1">
									<p class="mare-note-title">{note.title}</p>
									{#if note.body}<p class="mare-note-body">{note.body}</p>{/if}
									<p class="mare-muted text-[11px]">{relativeTime(note.created_at)}</p>
								</div>
								{#if !note.read_at}<span class="mare-dot mare-dot-accent"></span>{/if}
							</li>
						{/each}
					</ul>
				{:else}
					<p class="mare-empty">Tudo em dia por aqui.</p>
				{/if}
			</section>
		</aside>

		<!-- ================= salvos para depois ================= -->
		<section class="mare-saved" in:fly={enter(7)}>
			<header class="mare-side-head">
				<h2>Salvos para depois</h2>
				<a href={resolve('/publications')} class="mare-ghost-button">Ver todos</a>
			</header>
			{#if drafts.length}
				<div class="mare-saved-grid">
					{#each drafts as draft (draft.id)}
						{@const thumb = draftThumb(draft)}
						<a href={resolve('/publications/[id]', { id: draft.id })} class="mare-card mare-saved-card">
							<div class="mare-saved-thumb">
								{#if thumb}
									<MediaThumbnail item={thumb} class="size-full object-cover" />
								{:else}
									<ThemeIcon role="compose" class="size-6 opacity-50" />
								{/if}
							</div>
							<p class="mare-saved-title">{postTitle(draft)}</p>
							<p class="mare-muted text-[11px]">
								Rascunho · editado {relativeTime(draft.updated_at)}
							</p>
						</a>
					{/each}
				</div>
			{:else}
				<p class="mare-empty">Nenhum rascunho salvo.</p>
			{/if}
		</section>
	</div>
</div>

<style>
	.mare-dashboard {
		--mare-deep: oklch(0.27 0.045 172);
		--mare-deep-ink: oklch(0.96 0.015 165);
		--mare-orange: oklch(0.75 0.14 52);
		--mare-orange-ink: oklch(0.22 0.04 45);
		--mare-glass: color-mix(in oklch, var(--card) 82%, transparent);
		padding-inline: clamp(0.75rem, 2vw, 1.5rem);
	}
	.mare-grid {
		display: grid;
		gap: 1.25rem;
		grid-template-columns: minmax(0, 1fr);
	}
	@media (min-width: 80rem) {
		.mare-grid {
			grid-template-columns: minmax(0, 1fr) 22rem;
		}
		.mare-saved {
			grid-column: 1 / -1;
		}
	}
	.mare-main,
	.mare-side,
	.mare-stack {
		display: flex;
		min-width: 0;
		flex-direction: column;
		gap: 1.25rem;
	}
	.mare-row-3 {
		display: grid;
		gap: 1.25rem;
		grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
	}
	.mare-row-2 {
		display: grid;
		gap: 1.25rem;
		grid-template-columns: minmax(0, 1fr);
	}
	@media (min-width: 64rem) {
		.mare-row-2 {
			grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
		}
	}

	/* ---------- cartões ---------- */
	.mare-card {
		display: flex;
		min-width: 0;
		flex-direction: column;
		border-radius: 1.5rem;
		background: var(--mare-glass);
		backdrop-filter: blur(14px);
		box-shadow:
			0 1px 0 color-mix(in oklch, white 70%, transparent) inset,
			0 1px 2px color-mix(in oklch, var(--foreground) 5%, transparent),
			0 18px 40px -26px color-mix(in oklch, var(--mare-deep) 45%, transparent);
		padding: 1.1rem 1.2rem;
		transition:
			transform 220ms cubic-bezier(0.16, 1, 0.3, 1),
			box-shadow 220ms cubic-bezier(0.16, 1, 0.3, 1);
	}
	.mare-card:hover {
		transform: translateY(-2px);
	}
	.mare-card-head,
	.mare-side-head,
	.mare-cal-head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: 0.5rem;
		margin-bottom: 0.75rem;
	}
	.mare-card-head h2,
	.mare-side-head h2 {
		display: flex;
		align-items: center;
		gap: 0.4rem;
		font-size: 0.95rem;
		font-weight: 600;
	}
	.mare-cal-head h2 {
		font-size: 1.35rem;
		font-weight: 600;
		letter-spacing: -0.02em;
	}
	.mare-muted {
		color: var(--muted-foreground);
		font-size: 0.8rem;
	}
	.mare-empty {
		border-radius: 1rem;
		background: var(--mare-glass);
		color: var(--muted-foreground);
		font-size: 0.85rem;
		padding: 1rem;
	}
	.mare-chip {
		display: inline-flex;
		align-items: center;
		border-radius: 999px;
		background: color-mix(in oklch, var(--chart-1) 16%, var(--card));
		color: var(--foreground);
		font-size: 0.7rem;
		font-weight: 600;
		padding: 0.1rem 0.5rem;
	}
	.mare-chip-link:hover {
		background: color-mix(in oklch, var(--chart-1) 26%, var(--card));
	}
	.mare-icon-link,
	.mare-round {
		display: inline-grid;
		place-items: center;
		width: 2rem;
		height: 2rem;
		border-radius: 999px;
		color: var(--muted-foreground);
		transition: background 160ms;
	}
	.mare-icon-link:hover,
	.mare-round:hover {
		background: color-mix(in oklch, var(--foreground) 7%, transparent);
		color: var(--foreground);
	}
	.mare-round {
		border: 1px solid var(--border);
		background: var(--card);
	}

	/* ---------- faixa de boas-vindas ---------- */
	.mare-hero {
		position: relative;
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: 1.25rem;
		overflow: hidden;
		border-radius: 1.75rem;
		background:
			radial-gradient(ellipse at 100% 0%, oklch(0.42 0.07 172 / 0.6), transparent 55%),
			var(--mare-deep);
		color: var(--mare-deep-ink);
		padding: 1.5rem 1.75rem;
	}
	.mare-hero-title {
		font-size: clamp(1.5rem, 2.6vw, 2.1rem);
		font-weight: 600;
		letter-spacing: -0.03em;
		line-height: 1.1;
	}
	.mare-hero-title em {
		font-family: 'Playfair Display Variable', 'Playfair Display', Georgia, serif;
		font-style: italic;
		font-weight: 500;
		color: oklch(0.86 0.08 165);
	}
	.mare-hero-text {
		max-width: 34rem;
		margin: 0.4rem 0 1rem;
		color: color-mix(in oklch, var(--mare-deep-ink) 72%, transparent);
		font-size: 0.85rem;
	}
	.mare-hero-side {
		display: flex;
		flex-direction: column;
		align-items: flex-end;
		gap: 0.6rem;
	}
	.mare-online {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		border: 1px solid color-mix(in oklch, var(--mare-deep-ink) 22%, transparent);
		border-radius: 999px;
		font-size: 0.72rem;
		padding: 0.25rem 0.65rem;
	}
	.mare-pill-button {
		display: inline-flex;
		align-items: center;
		gap: 0.4rem;
		border-radius: 999px;
		background: var(--mare-orange);
		box-shadow: 0 8px 18px -10px oklch(0.6 0.15 50 / 0.8);
		color: var(--mare-orange-ink);
		font-size: 0.85rem;
		font-weight: 600;
		padding: 0.55rem 1.1rem;
		transition: transform 160ms, filter 160ms;
	}
	.mare-pill-button:hover {
		filter: brightness(0.96);
		transform: translateY(-1px);
	}
	.mare-ghost-button {
		display: inline-flex;
		align-items: center;
		border: 1px solid var(--border);
		border-radius: 999px;
		background: var(--card);
		font-size: 0.8rem;
		font-weight: 500;
		padding: 0.45rem 0.95rem;
	}
	.mare-ghost-button:hover {
		background: var(--navigation-hover);
	}

	/* ---------- avatares ---------- */
	.mare-avatar-stack {
		display: flex;
	}
	.mare-avatar {
		display: inline-grid;
		place-items: center;
		width: 2.4rem;
		height: 2.4rem;
		margin-left: -0.55rem;
		border: 2px solid var(--mare-deep);
		border-radius: 999px;
		background: oklch(0.88 0.06 165);
		color: var(--mare-deep);
		font-size: 0.75rem;
		font-weight: 700;
	}
	.mare-avatar:nth-child(2) {
		background: oklch(0.86 0.07 55);
	}
	.mare-avatar:nth-child(3) {
		background: oklch(0.86 0.05 240);
	}
	.mare-avatar:nth-child(4) {
		background: oklch(0.88 0.06 320);
	}
	.mare-avatar-more {
		background: var(--mare-deep-ink);
	}
	.mare-dot {
		display: inline-block;
		width: 0.45rem;
		height: 0.45rem;
		border-radius: 999px;
		background: oklch(0.78 0.16 150);
	}
	.mare-dot-accent {
		background: var(--mare-orange);
		flex-shrink: 0;
		margin-top: 0.4rem;
	}

	.mare-members {
		display: grid;
		gap: 0.75rem 0.5rem;
		grid-template-columns: repeat(3, minmax(0, 1fr));
	}
	.mare-members li {
		display: flex;
		min-width: 0;
		flex-direction: column;
		align-items: center;
		text-align: center;
	}
	.mare-avatar-lg {
		width: 3.1rem;
		height: 3.1rem;
		margin: 0 0 0.35rem;
		border: 3px solid var(--card);
		box-shadow: 0 0 0 1px var(--border);
		font-size: 0.85rem;
	}
	.mare-members li:nth-child(3n + 2) .mare-avatar-lg {
		background: oklch(0.86 0.07 55);
	}
	.mare-members li:nth-child(3n + 3) .mare-avatar-lg {
		background: oklch(0.86 0.05 240);
	}
	.mare-avatar-ghost {
		background: var(--muted) !important;
		color: var(--muted-foreground);
	}
	.mare-member-name {
		max-width: 100%;
		overflow: hidden;
		font-size: 0.72rem;
		font-weight: 600;
		line-height: 1.2;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.mare-member-role {
		color: var(--muted-foreground);
		font-size: 0.65rem;
	}

	/* ---------- números ---------- */
	.mare-big {
		display: flex;
		align-items: baseline;
		gap: 0.5rem;
		font-size: 2.6rem;
		font-variant-numeric: tabular-nums;
		font-weight: 500;
		letter-spacing: -0.04em;
		line-height: 1;
		margin-bottom: 1rem;
	}
	.mare-big-unit {
		color: var(--muted-foreground);
		font-size: 0.85rem;
		letter-spacing: 0;
	}
	.mare-huge {
		font-size: 3.6rem;
		font-variant-numeric: tabular-nums;
		font-weight: 400;
		letter-spacing: -0.05em;
		line-height: 1;
	}
	.mare-delta {
		border-radius: 999px;
		background: var(--success);
		color: var(--success-foreground);
		font-size: 0.7rem;
		font-weight: 600;
		letter-spacing: 0;
		padding: 0.1rem 0.45rem;
	}
	.mare-delta-down {
		background: var(--action-destructive);
		color: var(--action-destructive-foreground);
	}
	.mare-split-bar {
		display: flex;
		height: 0.55rem;
		gap: 3px;
		overflow: hidden;
		border-radius: 999px;
	}
	.mare-split-bar span {
		border-radius: 999px;
		animation: mare-grow-x 900ms cubic-bezier(0.16, 1, 0.3, 1) both;
		transform-origin: left;
	}
	.mare-legend {
		display: flex;
		flex-wrap: wrap;
		gap: 0.35rem 0.8rem;
		margin-top: 0.8rem;
		color: var(--muted-foreground);
		font-size: 0.7rem;
	}
	.mare-legend li {
		display: inline-flex;
		align-items: center;
		gap: 0.3rem;
	}
	.mare-legend i {
		width: 0.5rem;
		height: 0.5rem;
		border-radius: 999px;
	}
	.mare-bars {
		display: flex;
		height: 5.5rem;
		align-items: flex-end;
		gap: 0.4rem;
		margin-top: auto;
	}
	.mare-bar {
		flex: 1;
		height: var(--h);
		border-radius: 0.6rem;
		background: linear-gradient(180deg, var(--chart-1), color-mix(in oklch, var(--chart-1) 45%, var(--card)));
		animation: mare-grow-y 800ms cubic-bezier(0.16, 1, 0.3, 1) both;
		animation-delay: var(--d);
		transform-origin: bottom;
	}
	.mare-bar:nth-child(even) {
		background: linear-gradient(180deg, var(--chart-2), color-mix(in oklch, var(--chart-2) 40%, var(--card)));
	}

	/* ---------- estatísticas ---------- */
	.mare-toggle,
	.mare-tabs {
		display: inline-flex;
		gap: 0.2rem;
		border-radius: 999px;
		background: color-mix(in oklch, var(--foreground) 6%, transparent);
		padding: 0.2rem;
	}
	.mare-toggle button,
	.mare-tabs button {
		border-radius: 999px;
		color: var(--muted-foreground);
		font-size: 0.72rem;
		font-weight: 500;
		padding: 0.25rem 0.7rem;
		transition: background 160ms, color 160ms;
	}
	.mare-toggle button[aria-selected='true'],
	.mare-tabs button[aria-selected='true'] {
		background: var(--card);
		box-shadow: 0 1px 3px color-mix(in oklch, var(--foreground) 12%, transparent);
		color: var(--foreground);
	}
	.mare-tabs {
		margin-bottom: 0.75rem;
	}
	.mare-stats {
		display: flex;
		gap: 2rem;
	}
	.mare-ticks {
		display: flex;
		height: 1.4rem;
		gap: 3px;
		margin: 1rem 0;
	}
	.mare-ticks span {
		flex: 1;
		border-radius: 2px;
		background: color-mix(in oklch, var(--foreground) 9%, transparent);
		animation: mare-grow-y 500ms cubic-bezier(0.16, 1, 0.3, 1) both;
		animation-delay: var(--d);
		transform-origin: bottom;
	}
	.mare-ticks span.on {
		background: var(--chart-1);
	}
	.mare-ticks span.mid {
		background: color-mix(in oklch, var(--chart-2) 70%, var(--card));
	}
	.mare-stat-boxes {
		display: grid;
		gap: 0.75rem;
		grid-template-columns: 1fr 1fr;
	}
	.mare-stat-box {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 0.2rem;
		border-radius: 1rem;
		background: color-mix(in oklch, var(--foreground) 4%, transparent);
		color: var(--muted-foreground);
		font-size: 0.72rem;
		padding: 0.85rem;
		transition: background 160ms;
	}
	.mare-stat-box:hover {
		background: color-mix(in oklch, var(--foreground) 8%, transparent);
	}
	.mare-stat-box strong {
		color: var(--foreground);
		font-size: 1.35rem;
		font-weight: 600;
	}

	/* ---------- próximo post ---------- */
	.mare-next {
		display: flex;
		align-items: center;
		gap: 0.75rem;
		border-radius: 1.75rem;
		background: var(--mare-deep);
		color: var(--mare-deep-ink);
		padding: 0.9rem;
	}
	.mare-next-icon,
	.mare-next-go {
		display: grid;
		flex-shrink: 0;
		place-items: center;
		width: 2.4rem;
		height: 2.4rem;
		border-radius: 999px;
		background: color-mix(in oklch, var(--mare-deep-ink) 14%, transparent);
	}
	.mare-next-go {
		border: 1px solid color-mix(in oklch, var(--mare-deep-ink) 30%, transparent);
		background: transparent;
		transition: background 160ms;
	}
	.mare-next-go:hover {
		background: color-mix(in oklch, var(--mare-deep-ink) 14%, transparent);
	}
	.mare-next-title {
		overflow: hidden;
		font-size: 0.85rem;
		font-weight: 600;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.mare-next-time {
		color: color-mix(in oklch, var(--mare-deep-ink) 65%, transparent);
		font-size: 0.72rem;
	}

	/* ---------- ideia do dia ---------- */
	.mare-idea {
		flex: 1;
		background:
			radial-gradient(ellipse at 0% 100%, color-mix(in oklch, var(--mare-orange) 22%, transparent), transparent 55%),
			var(--mare-glass);
	}
	.mare-eyebrow {
		color: var(--muted-foreground);
		font-size: 0.7rem;
		font-weight: 600;
		letter-spacing: 0.08em;
		text-transform: uppercase;
	}
	.mare-idea-title {
		margin: 0.2rem 0 0.5rem;
		font-family: 'Playfair Display Variable', 'Playfair Display', Georgia, serif;
		font-size: 1.5rem;
		font-weight: 500;
		line-height: 1.1;
	}
	.mare-idea-text {
		display: -webkit-box;
		overflow: hidden;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 4;
		font-size: 0.85rem;
		line-height: 1.45;
		margin-bottom: 0.35rem;
	}

	/* ---------- coluna lateral ---------- */
	.mare-calendar {
		border-radius: 1.5rem;
		background: var(--mare-glass);
		padding: 1rem;
	}
	.mare-week {
		display: grid;
		grid-template-columns: repeat(7, minmax(0, 1fr));
		gap: 0.25rem;
	}
	.mare-day {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: 0.2rem;
		border-radius: 999px;
		padding: 0.45rem 0;
		transition: background 160ms;
	}
	.mare-day:hover {
		background: color-mix(in oklch, var(--foreground) 6%, transparent);
	}
	.mare-day small {
		color: var(--muted-foreground);
		font-size: 0.65rem;
		text-transform: capitalize;
	}
	.mare-day b {
		font-size: 0.9rem;
		font-weight: 600;
	}
	.mare-day i {
		width: 0.3rem;
		height: 0.3rem;
		border-radius: 999px;
	}
	.mare-day i.has {
		background: var(--mare-orange);
	}
	.mare-day.today {
		background: var(--mare-deep);
		color: var(--mare-deep-ink);
	}
	.mare-day.today small {
		color: color-mix(in oklch, var(--mare-deep-ink) 70%, transparent);
	}
	.mare-media-row {
		display: flex;
		gap: 0.75rem;
		overflow-x: auto;
		padding-bottom: 0.4rem;
		scroll-snap-type: x mandatory;
		scrollbar-width: thin;
	}
	.mare-media-card {
		flex: 0 0 9.5rem;
		border-radius: 1.1rem;
		background: var(--card);
		box-shadow: 0 10px 24px -20px color-mix(in oklch, var(--mare-deep) 60%, transparent);
		padding: 0.45rem 0.45rem 0.6rem;
		scroll-snap-align: start;
		transition: transform 200ms cubic-bezier(0.16, 1, 0.3, 1);
	}
	.mare-media-card:hover {
		transform: translateY(-3px);
	}
	.mare-media-thumb {
		position: relative;
		aspect-ratio: 4 / 3;
		overflow: hidden;
		border-radius: 0.8rem;
		background: color-mix(in oklch, var(--chart-1) 12%, var(--card));
	}
	.mare-media-thumb :global(img),
	.mare-saved-thumb :global(img) {
		width: 100%;
		height: 100%;
		object-fit: cover;
	}
	.mare-media-badge {
		position: absolute;
		right: 0.35rem;
		bottom: 0.35rem;
		border-radius: 999px;
		background: oklch(0.2 0.02 172 / 0.75);
		color: white;
		font-size: 0.6rem;
		font-weight: 600;
		padding: 0.05rem 0.4rem;
	}
	.mare-media-name {
		overflow: hidden;
		margin-top: 0.4rem;
		font-size: 0.72rem;
		font-weight: 600;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.mare-notes {
		display: flex;
		flex-direction: column;
		gap: 0.5rem;
	}
	.mare-notes li {
		display: flex;
		gap: 0.65rem;
		border-radius: 1rem;
		background: var(--mare-glass);
		padding: 0.7rem;
	}
	.mare-note-icon {
		display: grid;
		flex-shrink: 0;
		place-items: center;
		width: 2rem;
		height: 2rem;
		border-radius: 999px;
		background: color-mix(in oklch, var(--chart-1) 14%, var(--card));
		color: var(--chart-1);
	}
	.mare-note-title {
		font-size: 0.78rem;
		font-weight: 600;
		line-height: 1.3;
	}
	.mare-note-body {
		display: -webkit-box;
		overflow: hidden;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		color: var(--muted-foreground);
		font-size: 0.72rem;
	}

	/* ---------- salvos para depois ---------- */
	.mare-saved-grid {
		display: grid;
		gap: 1rem;
		grid-template-columns: repeat(auto-fill, minmax(12rem, 1fr));
	}
	.mare-saved-card {
		padding: 0.5rem 0.5rem 0.75rem;
	}
	.mare-saved-thumb {
		display: grid;
		aspect-ratio: 16 / 10;
		overflow: hidden;
		place-items: center;
		border-radius: 1rem;
		background:
			radial-gradient(ellipse at 30% 20%, color-mix(in oklch, var(--chart-1) 18%, transparent), transparent 60%),
			color-mix(in oklch, var(--chart-2) 10%, var(--card));
		margin-bottom: 0.5rem;
	}
	.mare-saved-title {
		display: -webkit-box;
		overflow: hidden;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		font-size: 0.8rem;
		font-weight: 600;
		line-height: 1.3;
		padding-inline: 0.25rem;
	}
	.mare-saved-card .mare-muted {
		padding-inline: 0.25rem;
	}

	@keyframes mare-grow-y {
		from {
			transform: scaleY(0.05);
			opacity: 0.3;
		}
	}
	@keyframes mare-grow-x {
		from {
			transform: scaleX(0);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.mare-bar,
		.mare-ticks span,
		.mare-split-bar span {
			animation: none;
		}
	}
</style>
