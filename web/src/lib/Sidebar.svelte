<script lang="ts">
  import type { Workspace } from './api'
  import { inbox } from './inbox.svelte'
  import { projects, route, session } from './state.svelte'
  import ThemeMenu from './ThemeMenu.svelte'
  import { t } from './i18n.svelte'

  let { ws, code, fixed, signOut }: { ws: Workspace | undefined; code: string | undefined; fixed: boolean; signOut: () => void } = $props()
  let small = $state(localStorage.getItem('sidebar') === 'small')
  let sheet: HTMLDialogElement
  const list = $derived(ws && projects.byWorkspace[ws.id])
  const settingsName = $derived(ws ? t('Anggota dan pengaturan') : t('Pengaturan'))
  const settingsLink = $derived(ws ? `/w/${ws.slug}/settings` : '/settings')

  const count = $derived(inbox.unread > 99 ? '99+' : String(inbox.unread))
  const inboxName = $derived(inbox.unread ? t('Notifikasi, {0} belum dibaca', inbox.unread) : t('Notifikasi'))

  function resize() {
    small = !small
    localStorage.setItem('sidebar', small ? 'small' : 'full')
  }
  // Tombol kembali di HP juga menutup menu.
  $effect(() => {
    route.path
    sheet.close()
  })
</script>

{#snippet badge(place: string)}
  {#if inbox.unread}<span class={['min-w-5 rounded-full bg-mark px-1.5 text-center text-xs leading-5 font-bold text-primary-foreground tabular-nums', place]} aria-hidden="true">{count}</span>{/if}
{/snippet}

<!-- Ikon memakai bentuk batang yang sama dengan logo. -->
{#snippet icon(name: 'menu' | 'inbox' | 'settings' | 'out' | 'fold')}
  <svg viewBox="0 0 20 20" class="size-5 shrink-0" fill="currentColor" aria-hidden="true">
    {#if name === 'menu'}
      <rect x="2" y="3" width="11" height="3" rx="1.5" /><rect x="2" y="8.5" width="16" height="3" rx="1.5" /><rect x="2" y="14" width="8" height="3" rx="1.5" />
    {:else if name === 'inbox'}
      <path d="M10 1.500a5.500 5.500 0 0 0-5.500 5.500v4L2.500 14v1h15v-1l-2-3V7A5.500 5.500 0 0 0 10 1.500z" /><rect x="7.500" y="16.200" width="5" height="2.300" rx="1.150" />
    {:else if name === 'settings'}
      <rect x="2" y="5" width="16" height="2" rx="1" /><circle cx="13" cy="6" r="3" /><rect x="2" y="13" width="16" height="2" rx="1" /><circle cx="7" cy="14" r="3" />
    {:else if name === 'out'}
      <path d="M3 3h7v2.4H5.4v9.2H10V17H3z" /><path d="M12.4 5.6 17 10l-4.600 4.400-1.600-1.700 1.500-1.500H8V8.800h4.300l-1.500-1.500z" />
    {:else}
      <path d="M2 3h16v14H2zm2.400 2.400v9.200h3V5.400zm5.200 0v9.200h6V5.400z" fill-rule="evenodd" />
    {/if}
  </svg>
{/snippet}

{#snippet item(href: string, name: string, short: string, current: 'page' | 'true' | undefined, mini: boolean)}
  <li>
    <a {href} class={['shell-item', mini && 'justify-center px-0!']} aria-current={current} aria-label={mini ? name : undefined} title={mini ? name : undefined} onclick={() => sheet.close()}>
      {#if mini}<span class="text-xs font-bold">{short}</span>{:else}<span class="truncate">{name}</span>{/if}
    </a>
  </li>
{/snippet}

{#snippet menu(mini: boolean)}
  <nav aria-label={t('Menu utama')} class="min-h-0 flex-1 overflow-y-auto px-2 pb-4">
    <p class={['shell-label', mini && 'sr-only']}>{t('Ruang kerja')}</p>
    <ul>
      {#each session.workspaces as w (w.id)}
        {@render item('/w/' + w.slug, w.name, w.name.slice(0, 2).toUpperCase(), w.id !== ws?.id ? undefined : code ? 'true' : 'page', mini)}
      {:else}<li class={['px-3 text-sm text-white/65', mini && 'sr-only']}>{t('Belum ada')}</li>{/each}
    </ul>
    {#if ws}
      <p class={['shell-label', mini && 'mx-2 my-3 h-px overflow-hidden bg-white/30 p-0! text-transparent']}>{t('Proyek')}</p>
      <ul>
        {#each list ?? [] as p (p.id)}
          {@render item(`/w/${ws.slug}/${p.identifier}`, p.name, p.identifier.slice(0, 4), p.identifier === code ? 'page' : undefined, mini)}
        {:else}<li class={['px-3 text-sm text-white/65', mini && 'sr-only']}>{list ? t('Belum ada') : t('Memuat…')}</li>{/each}
      </ul>
    {/if}
  </nav>
  <div class="shrink-0 border-t border-white/20 p-2">
    <a href="/notifications" class={['shell-item relative', mini && 'justify-center px-0!']} aria-current={route.path === '/notifications' ? 'page' : undefined} aria-label={inboxName} title={mini ? inboxName : undefined} onclick={() => sheet.close()}>
      {@render icon('inbox')}{#if !mini}{t('Notifikasi')}{/if}{@render badge(mini ? 'absolute top-1 right-1' : 'ml-auto')}
    </a>
    <a href={settingsLink} class={['shell-item', mini && 'justify-center px-0!']} aria-current={code === 'settings' || route.path === '/settings' ? 'page' : undefined} aria-label={mini ? settingsName : undefined} title={mini ? settingsName : undefined} onclick={() => sheet.close()}>
      {@render icon('settings')}{#if !mini}{settingsName}{/if}
    </a>
    <ThemeMenu {mini} />
    <button class={['shell-item', mini && 'justify-center px-0!']} aria-label={t('Keluar')} title={mini ? t('Keluar') : undefined} onclick={signOut}>
      {@render icon('out')}{#if !mini}{t('Keluar')}<span class="ml-auto min-w-0 truncate font-normal text-white/65">{session.user?.name}</span>{/if}
    </button>
  </div>
{/snippet}

{#snippet brand()}
  <a href="/" class="flex min-h-11 items-center gap-2 rounded-lg px-1 font-display text-lg font-bold tracking-tight" onclick={() => sheet.close()}><img src="/icon.svg" alt="" width="32" height="32" />Sprintline</a>
{/snippet}

<header class="shell flex shrink-0 items-center justify-between py-1.5 pr-2 pl-3 md:hidden">
  {@render brand()}
  <a href="/notifications" class="relative ml-auto grid size-11 place-items-center rounded-lg hover:bg-white/15 aria-[current=page]:bg-white aria-[current=page]:text-[#141413]" aria-label={inboxName} aria-current={route.path === '/notifications' ? 'page' : undefined}>{@render icon('inbox')}{@render badge('absolute top-0.5 right-0.5')}</a>
  <button class="grid size-11 place-items-center rounded-lg hover:bg-white/15" aria-label={t('Buka menu')} aria-haspopup="dialog" onclick={() => sheet.showModal()}>{@render icon('menu')}</button>
</header>

<dialog bind:this={sheet} closedby="any" aria-label="Menu" class="shell m-0 ml-auto h-dvh max-h-none w-72 max-w-[85vw] flex-col backdrop:bg-black/60 open:flex">
  <div class="flex items-center justify-between py-1.5 pr-2 pl-3">
    {@render brand()}
    <button class="min-h-11 rounded-lg px-3 text-sm font-medium hover:bg-white/15" onclick={() => sheet.close()}>{t('Tutup')}</button>
  </div>
  {@render menu(false)}
</dialog>

<aside class={['shell hidden shrink-0 flex-col md:flex', small ? 'w-16' : 'w-60', !fixed && 'sticky top-0 h-dvh']}>
  <div class={['flex items-center py-3', small ? 'flex-col gap-1' : 'justify-between pr-2 pl-3']}>
    {#if small}<a href="/" class="grid size-11 place-items-center rounded-lg"><img src="/icon.svg" alt="Sprintline" width="32" height="32" /></a>{:else}{@render brand()}{/if}
    <button class="grid size-11 place-items-center rounded-lg text-white/85 hover:bg-white/15 hover:text-white" aria-label={small ? t('Lebarkan menu') : t('Lipat menu')} title={small ? t('Lebarkan menu') : t('Lipat menu')} aria-expanded={!small} onclick={resize}>{@render icon('fold')}</button>
  </div>
  {@render menu(small)}
</aside>
