<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { registerSW } from 'virtual:pwa-register'
  import { loadProjects, logout, onLink, projects, refresh, route, session } from './lib/state.svelte'
  import { message } from './lib/api'
  import EmailLink from './pages/EmailLink.svelte'
  import Home from './pages/Home.svelte'
  import Invite from './pages/Invite.svelte'
  import Login from './pages/Login.svelte'
  import Verify from './pages/Verify.svelte'
  import Project from './pages/Project.svelte'
  import WorkspaceHome from './pages/WorkspaceHome.svelte'
  import WorkspaceSettings from './pages/WorkspaceSettings.svelte'
  import { notify } from './lib/notify'
  import { net } from './lib/offline.svelte'
  import { checkInbox } from './lib/inbox.svelte'
  import LangSetting from './lib/LangSetting.svelte'
  import Sidebar from './lib/Sidebar.svelte'
  import { t } from './lib/i18n.svelte'

  let updateReady = $state(false)
  const update = registerSW({ onNeedRefresh: () => (updateReady = true) })
  refresh()

  $effect(() => {
    if (session.user) checkInbox()
  })

  // /w/{ruang}, /w/{ruang}/settings, /w/{ruang}/{KODE}/{tampilan atau nomor}
  const parts = $derived(route.path.startsWith('/w/') ? route.path.slice(3).split('/') : undefined)
  const wsKey = $derived(parts?.[0])
  // Tautan lama yang memakai ID tetap dapat dibuka.
  const ws = $derived(session.workspaces.find((w) => w.slug === wsKey || w.id === wsKey))
  const code = $derived(parts?.[1])
  const project = $derived(ws && projects.byWorkspace[ws.id]?.find((p) => p.identifier === code))
  let projectError = $state('')
  $effect(() => {
    if (!ws) return
    projectError = ''
    loadProjects(ws.id).catch((e) => (projectError = message(e)))
  })
  const emailPages = { '/signup': 'signup', '/magic': 'magic', '/reset': 'reset' } as const
  const purpose = $derived(emailPages[route.path as keyof typeof emailPages])

  async function signOut() {
    try {
      await logout()
    } catch (e) {
      notify(message(e), 'error')
    }
  }
</script>

<svelte:document onclick={onLink} />

<div class={['flex flex-col', project ? 'h-dvh' : 'min-h-dvh']}>
{#if net.offline}
  <p role="status" class="bg-mark px-4 py-1.5 text-center text-sm font-medium text-primary-foreground">{t('Offline. Menampilkan data terakhir, perubahan belum bisa disimpan.')}</p>
{/if}
<div class="flex min-h-0 flex-1 flex-col md:flex-row">
{#if session.user}<Sidebar {ws} {code} fixed={!!project} {signOut} />{/if}
<div class="flex min-h-0 min-w-0 flex-1 flex-col">


{#if !session.ready}
  <p class="hint p-8 text-center" role="status">{t('Memuat…')}</p>
{:else if session.error}
  <main class="mx-auto w-full max-w-md px-4 py-16 text-center">
    <h1>{t('Belum terhubung')}</h1>
    <p class="hint mt-2">{session.error}</p>
    <Button class="mt-6" onclick={refresh}>{t('Coba lagi')}</Button>
  </main>
{:else if route.path === '/verify'}
  <Verify />
{:else if route.path === '/invite'}
  <Invite />
{:else if !session.user}
  {#if purpose}{#key purpose}<EmailLink {purpose} />{/key}{:else}<Login />{/if}
{:else if route.path === '/settings'}
  <main class="w-full max-w-5xl px-4 py-6 md:px-10 md:py-10">
    <h1>{t('Pengaturan')}</h1>
    <div class="mt-6 border-t-2 border-foreground pt-4"><LangSetting /></div>
    {#await import('./lib/NotifySetting.svelte') then m}<div class="mt-3"><m.default /></div>{/await}
  </main>
{:else if route.path === '/notifications'}
  {#await import('./pages/Notifications.svelte')}
    <p class="hint p-8 text-center" role="status">{t('Memuat…')}</p>
  {:then m}<m.default />
  {:catch}<p role="alert" class="p-8 text-center">{t('Halaman tidak dapat dimuat. Periksa koneksi Anda.')}</p>{/await}
{:else if ws && code === 'settings'}
  {#key ws.id}<WorkspaceSettings id={ws.id} />{/key}
{:else if ws && project}
  {#key project.id}<Project {project} workspace={ws} sub={parts?.[2] ?? ''} item={parts?.[3] ?? ''} />{/key}
{:else if ws && projectError}
  <p role="alert" class="p-8 text-center">{projectError}</p>
{:else if ws && code && !projects.byWorkspace[ws.id]}
  <p class="hint p-8 text-center" role="status">{t('Memuat…')}</p>
{:else if ws && code}
  <main class="mx-auto w-full max-w-md px-4 py-16 text-center">
    <h1>{t('Proyek tidak ditemukan')}</h1>
    <p class="hint mt-2">{t('Kodenya mungkin sudah diganti, atau Anda tidak memiliki akses.')}</p>
    <Button class="mt-6" href={'/w/' + ws.slug}>{t('Lihat semua proyek')}</Button>
  </main>
{:else if ws}
  {#key ws.id}<WorkspaceHome workspace={ws} />{/key}
{:else if wsKey}
  <main class="mx-auto w-full max-w-md px-4 py-16 text-center">
    <h1>{t('Ruang kerja tidak ditemukan')}</h1>
    <p class="hint mt-2">{t('Alamatnya mungkin salah, atau Anda bukan anggotanya.')}</p>
    <Button class="mt-6" href="/">{t('Lihat ruang kerja saya')}</Button>
  </main>
{:else}
  <Home />
{/if}
</div>
</div>
</div>

{#if session.user}{#await import('$lib/components/ui/sonner') then m}<m.Toaster />{/await}{/if}

{#if updateReady}
  <div role="status" class="fixed inset-x-4 z-40 rounded-lg border border-foreground bottom-4 bg-card mx-auto flex max-w-md items-center gap-3 p-3 shadow-lg">
    <span class="text-sm">{t('Versi baru tersedia.')}</span>
    <Button variant="outline" class="ml-auto" onclick={() => (updateReady = false)}>{t('Nanti')}</Button>
    <Button onclick={() => update(true)}>{t('Perbarui')}</Button>
  </div>
{/if}
