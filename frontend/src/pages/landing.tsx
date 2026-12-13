import { useColorMode } from '@kobalte/core'
import { A } from '@solidjs/router'
import { AiFillStar } from 'solid-icons/ai'
import { FiArrowRight, FiEye, FiList, FiMoon, FiRss, FiSun } from 'solid-icons/fi'
import { ImGithub } from 'solid-icons/im'
import { Component, createMemo, createSignal, For, Show } from 'solid-js'
import { buttonVariants } from '~/components/ui/button'
import { cn } from '~/lib/utils'

type SourceFilter = 'all' | 'star' | 'watch' | 'list'
type FeedFormat = 'rss' | 'atom'

type SampleRelease = {
	owner: string
	repo: string
	tag: string
	source: 'star' | 'watch'
	inSelfHostedList?: boolean
	prerelease?: boolean
	releasedAgo: string
}

const SAMPLE_RELEASES: SampleRelease[] = [
	{
		owner: 'solidjs',
		repo: 'solid',
		tag: 'v1.9.19',
		source: 'star',
		releasedAgo: '2h ago',
	},
	{
		owner: 'tailwindlabs',
		repo: 'tailwindcss',
		tag: 'v4.1.0-beta.2',
		source: 'star',
		prerelease: true,
		releasedAgo: '5h ago',
	},
	{
		owner: 'caddyserver',
		repo: 'caddy',
		tag: 'v2.10.0',
		source: 'watch',
		inSelfHostedList: true,
		releasedAgo: '1d ago',
	},
	{
		owner: 'golang',
		repo: 'go',
		tag: 'go1.24.2',
		source: 'watch',
		releasedAgo: '2d ago',
	},
	{
		owner: 'immich-app',
		repo: 'immich',
		tag: 'v1.131.3',
		source: 'star',
		inSelfHostedList: true,
		releasedAgo: '3d ago',
	},
]

const SOURCE_OPTIONS: { id: SourceFilter; label: string }[] = [
	{ id: 'all', label: 'All' },
	{ id: 'star', label: 'Starred' },
	{ id: 'watch', label: 'Watched' },
	{ id: 'list', label: 'Self-hosted' },
]

const LandingPage: Component = () => {
	const { colorMode, setColorMode } = useColorMode()
	const [source, setSource] = createSignal<SourceFilter>('all')
	const [includePrereleases, setIncludePrereleases] = createSignal(true)
	const [format, setFormat] = createSignal<FeedFormat>('rss')

	const toggleTheme = () => {
		setColorMode(colorMode() === 'dark' ? 'light' : 'dark')
	}

	const visibleReleases = createMemo(() =>
		SAMPLE_RELEASES.filter(item => {
			if (!includePrereleases() && item.prerelease) return false
			if (source() === 'star') return item.source === 'star'
			if (source() === 'watch') return item.source === 'watch'
			if (source() === 'list') return Boolean(item.inSelfHostedList)
			return true
		})
	)

	const feedQuery = createMemo(() => {
		const params = new URLSearchParams()
		params.set('prerelease', includePrereleases().toString())
		if (source() === 'star') params.set('starType', '1')
		if (source() === 'watch') params.set('starType', '2')
		if (source() === 'list') params.set('list', '42')
		return params.toString()
	})

	return (
		<div class="flex min-h-svh flex-col bg-background text-foreground antialiased">
			<header class="mx-auto flex w-full max-w-2xl items-center justify-between px-5 pt-6 pb-4 sm:px-6">
				<A href="/" class="inline-flex items-center gap-2 text-sm font-medium tracking-tight text-foreground">
					<span class="inline-flex size-5.5 items-center justify-center rounded-md bg-primary text-primary-foreground">
						<FiRss class="size-3" />
					</span>
					<span>releases.one</span>
				</A>

				<div class="flex items-center gap-1.5">
					<a
						href="https://github.com/benjasper/releases.one"
						target="_blank"
						rel="noopener noreferrer"
						aria-label="Source code on GitHub"
						class={cn(buttonVariants({ variant: 'ghost', size: 'icon' }), 'size-8 text-muted-foreground')}
					>
						<ImGithub class="size-4" />
					</a>
					<button
						type="button"
						onClick={toggleTheme}
						aria-label="Toggle color theme"
						class={cn(
							buttonVariants({ variant: 'ghost', size: 'icon' }),
							'relative size-8 cursor-pointer text-muted-foreground'
						)}
					>
						<FiSun class="size-4 rotate-0 scale-100 transition-transform dark:-rotate-90 dark:scale-0" />
						<FiMoon class="absolute size-4 rotate-90 scale-0 transition-transform dark:rotate-0 dark:scale-100" />
					</button>
					<A
						href="/login"
						class={cn(buttonVariants({ variant: 'outline', size: 'sm' }), 'ml-1 h-8 px-3 text-xs')}
					>
						Login
					</A>
				</div>
			</header>

			<main class="mx-auto flex w-full max-w-2xl flex-1 flex-col justify-center px-5 py-6 sm:px-6 sm:py-8">
				<section class="space-y-4">
					<h1 class="text-balance text-3xl font-semibold leading-[1.12] tracking-[-0.03em] sm:text-[2.25rem]">
						Your starred GitHub repositories, as a feed.
					</h1>
					<p class="max-w-xl text-base leading-relaxed text-muted-foreground">
						Turn your starred and watched repositories into an RSS or Atom feed, or read releases in the web
						timeline. Free and open source.
					</p>
					<div class="flex flex-wrap items-center gap-3 pt-1">
						<A href="/login" class={cn(buttonVariants({ variant: 'default' }), 'gap-2')}>
							Get my feed URL
							<FiArrowRight class="size-4" />
						</A>
						<a
							href="https://github.com/benjasper/releases.one"
							target="_blank"
							rel="noopener noreferrer"
							class={cn(buttonVariants({ variant: 'outline' }), 'gap-2')}
						>
							<ImGithub class="size-4" />
							View source
						</a>
					</div>
				</section>

				<section class="mt-8" aria-label="Example release feed">
					<div class="overflow-hidden rounded-xl border border-border bg-card shadow-[0_1px_2px_rgba(0,0,0,0.03),0_12px_32px_-12px_rgba(0,0,0,0.07)] dark:shadow-none">
						<div class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-muted/35 px-3 py-2.5 sm:px-3.5">
							<div class="no-scrollbar inline-flex max-w-full items-center gap-0.5 overflow-x-auto rounded-lg bg-muted/70 p-0.5 text-xs">
								<For each={SOURCE_OPTIONS}>
									{option => (
										<button
											type="button"
											onClick={() => setSource(option.id)}
											aria-pressed={source() === option.id}
											class={cn(
												'inline-flex shrink-0 cursor-pointer items-center gap-1.5 rounded-md px-2 py-1 font-medium whitespace-nowrap transition-colors',
												source() === option.id
													? 'bg-background text-foreground shadow-2xs'
													: 'text-muted-foreground hover:text-foreground'
											)}
										>
											<Show when={option.id === 'star'}>
												<AiFillStar class="size-3" />
											</Show>
											<Show when={option.id === 'watch'}>
												<FiEye class="size-3" />
											</Show>
											<Show when={option.id === 'list'}>
												<FiList class="size-3" />
											</Show>
											{option.label}
										</button>
									)}
								</For>
							</div>

							<div class="flex items-center gap-2">
								<button
									type="button"
									role="switch"
									aria-checked={includePrereleases()}
									onClick={() => setIncludePrereleases(prev => !prev)}
									class="inline-flex cursor-pointer items-center gap-1.5 rounded-md px-1.5 py-1 text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
								>
									<span
										class={cn(
											'inline-flex h-3.5 w-6 items-center rounded-full p-0.5 transition-colors',
											includePrereleases() ? 'bg-primary' : 'bg-input'
										)}
									>
										<span
											class={cn(
												'size-2.5 rounded-full bg-background transition-transform',
												includePrereleases() ? 'translate-x-2.5' : 'translate-x-0'
											)}
										/>
									</span>
									<span class={cn(includePrereleases() && 'text-foreground')}>Prereleases</span>
								</button>

								<div class="inline-flex items-center rounded-md border border-border bg-background p-0.5 font-mono text-[11px]">
									<button
										type="button"
										onClick={() => setFormat('rss')}
										aria-pressed={format() === 'rss'}
										class={cn(
											'cursor-pointer rounded-xs px-1.5 py-0.5 transition-colors',
											format() === 'rss'
												? 'bg-primary text-primary-foreground'
												: 'text-muted-foreground hover:text-foreground'
										)}
									>
										rss
									</button>
									<button
										type="button"
										onClick={() => setFormat('atom')}
										aria-pressed={format() === 'atom'}
										class={cn(
											'cursor-pointer rounded-xs px-1.5 py-0.5 transition-colors',
											format() === 'atom'
												? 'bg-primary text-primary-foreground'
												: 'text-muted-foreground hover:text-foreground'
										)}
									>
										atom
									</button>
								</div>
							</div>
						</div>

						<div class="no-scrollbar flex items-center gap-2 overflow-x-auto border-b border-border/80 bg-muted/15 px-3.5 py-2 font-mono text-xs">
							<FiRss class="size-3.5 shrink-0 text-muted-foreground" />
							<span class="whitespace-nowrap">
								<span class="text-muted-foreground">releases.one/</span>
								<span class="font-medium text-foreground">{format()}</span>
								<span class="text-muted-foreground">/a7f3c9?</span>
								<span class="text-foreground">{feedQuery()}</span>
							</span>
						</div>

						<ul class="divide-y divide-border/80">
							<For each={visibleReleases()}>
								{item => (
									<li class="flex items-center justify-between gap-4 px-3.5 py-3 transition-colors hover:bg-muted/30">
										<div class="flex min-w-0 items-center gap-2.5">
											<Show
												when={item.source === 'star'}
												fallback={<FiEye class="size-3.5 shrink-0 text-muted-foreground/70" />}
											>
												<AiFillStar class="size-3.5 shrink-0 text-muted-foreground/70" />
											</Show>
											<div class="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
												<span class="truncate text-sm">
													<span class="text-muted-foreground">{item.owner}/</span>
													<span class="font-medium text-foreground">{item.repo}</span>
												</span>
												<span class="rounded border border-border bg-muted/50 px-1.5 py-0.5 font-mono text-[11px] leading-none text-foreground tabular-nums">
													{item.tag}
												</span>
												<Show when={item.prerelease}>
													<span class="rounded border border-border/80 px-1.5 py-0.5 text-[10px] leading-none text-muted-foreground">
														pre
													</span>
												</Show>
											</div>
										</div>
										<span class="shrink-0 font-mono text-xs text-muted-foreground tabular-nums">
											{item.releasedAgo}
										</span>
									</li>
								)}
							</For>
						</ul>
					</div>
				</section>

				<section class="mt-8 grid grid-cols-1 gap-6 border-t border-border/70 pt-7 sm:grid-cols-3 sm:gap-8">
					<div>
						<h2 class="text-sm font-medium text-foreground">RSS, Atom, or web</h2>
						<p class="mt-1 text-sm leading-relaxed text-muted-foreground">
							Drop the URL into any feed reader, or check releases in the web timeline.
						</p>
					</div>
					<div>
						<h2 class="text-sm font-medium text-foreground">Filtered to your lists</h2>
						<p class="mt-1 text-sm leading-relaxed text-muted-foreground">
							Separate feeds for starred repos, watched repos, or any GitHub star list.
						</p>
					</div>
					<div>
						<h2 class="text-sm font-medium text-foreground">Read-only &amp; open source</h2>
						<p class="mt-1 text-sm leading-relaxed text-muted-foreground">
							Reads your stars and subscriptions via GitHub. Self-hostable with Docker.
						</p>
					</div>
				</section>
			</main>

			<footer class="border-t border-border/70 py-5">
				<div class="mx-auto flex w-full max-w-2xl flex-col items-start justify-between gap-3 px-5 text-xs text-muted-foreground sm:flex-row sm:items-center sm:px-6">
					<p>
						Open-source project by{' '}
						<a
							href="https://benjaminjasper.com"
							class="text-foreground/80 underline-offset-4 hover:text-foreground hover:underline"
							target="_blank"
							rel="noopener noreferrer"
						>
							Benjamin Jasper
						</a>
						.
					</p>
					<a
						href="https://github.com/benjasper/releases.one"
						class="inline-flex items-center gap-1.5 transition-colors hover:text-foreground"
						target="_blank"
						rel="noopener noreferrer"
					>
						<ImGithub class="size-3.5" />
						<span>benjasper/releases.one</span>
					</a>
				</div>
			</footer>
		</div>
	)
}

export default LandingPage
