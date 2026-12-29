<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { message, read } from '../lib/api'
  import { locale, t } from '../lib/i18n.svelte'
  import { inbox, markRead, type Note } from '../lib/inbox.svelte'
  import { notify } from '../lib/notify'

  let list = $state.raw<Note[] | null>(null)
  let error = $state('')
  const unread = $derived(list?.some((n) => !n.read))
  const time = $derived(new Intl.DateTimeFormat(locale(), { dateStyle: 'medium', timeStyle: 'short' }))

  async function load() {
    try {
      list = await read<Note[]>('/notifications')
      error = ''
    } catch (e) {
      if (!list) error = message(e)
    }
  }
  $effect(() => {
    inbox.changed
    load()
  })

  function describe(n: Note) {
    const who = n.actor || t('Mantan anggota')
    const code = `${n.identifier}-${n.number}`
    if (n.page_id) return t('{0} menyebut Anda di halaman {1}', who, n.identifier)
    if (n.type === 'mention') return t('{0} menyebut Anda di {1}', who, code)
    if (n.type === 'assigned') return t('{0} menugaskan {1} kepada Anda', who, code)
    return t('{0} berkomentar di {1}', who, code)
  }

  async function readAll() {
    try {
      await markRead({ until: list![0].created_at })
      await load()
    } catch (e) {
      notify(message(e), 'error')
    }
  }
</script>

<main class="w-full max-w-5xl px-4 py-6 md:px-10 md:py-10">
  <div class="flex min-h-11 flex-wrap items-center justify-between gap-3">
    <h1>{t('Notifikasi')}</h1>
    {#if unread}<Button variant="outline" onclick={readAll}>{t('Tandai semua dibaca')}</Button>{/if}
  </div>
  {#if error}
    <p role="alert" class="mt-6">{error}</p>
    <Button class="mt-4" onclick={load}>{t('Coba lagi')}</Button>
  {:else if !list}
    <p class="hint mt-6" role="status">{t('Memuat…')}</p>
  {:else}
    {#if list.length}
      <ul class="rows mt-6">
        {#each list as n (n.id)}
          <li>
            <a href={`/w/${n.workspace}/${n.identifier}/${n.page_id ? 'pages/' + n.page_id : n.number}`} class="flex min-h-16 items-center gap-3 px-2 py-3 hover:bg-card">
              <span class={['h-3 w-1.5 shrink-0 rounded-full', !n.read && 'bg-mark']} aria-hidden="true"></span>
              <span class="min-w-0 flex-1">
                <span class={['block truncate', n.read ? 'font-medium' : 'font-bold']}>{n.title}{#if !n.read}<span class="sr-only">, {t('belum dibaca')}</span>{/if}</span>
                <span class="hint block wrap-anywhere">{describe(n)}, <time datetime={new Date(n.created_at).toISOString()}>{time.format(n.created_at)}</time></span>
              </span>
            </a>
          </li>
        {/each}
      </ul>
    {/if}
    {#if list.length === 100}<p class="hint mt-4">{t('Hanya 100 notifikasi terbaru yang ditampilkan.')}</p>{/if}
    {#if !list.length}<p class="hint mt-4">{t('Belum ada notifikasi. Anda diberi tahu saat ditugaskan, disebut dengan @nama, atau ada komentar baru di tugas yang Anda ikuti.')}</p>{/if}
  {/if}
</main>
