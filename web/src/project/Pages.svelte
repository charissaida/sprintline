<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { Checkbox } from '$lib/components/ui/checkbox'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { api, message, newID, read, type PageInfo } from '../lib/api'
  import { locale, t } from '../lib/i18n.svelte'
  import { notify } from '../lib/notify'
  import type { ProjectData } from '../lib/project.svelte'
  import { go } from '../lib/state.svelte'
  import PageView from './PageView.svelte'

  let { data, id, base, tasks, canEdit }: { data: ProjectData; id: string; base: string; tasks: string; canEdit: boolean } = $props()
  let list = $state.raw<PageInfo[] | null>(null)
  let error = $state('')
  let form = $state<{ id: string; name: string; own: boolean } | null>(null)
  let busy = $state(false)
  const time = $derived(new Intl.DateTimeFormat(locale(), { dateStyle: 'medium', timeStyle: 'short' }))

  let asked = 0
  async function load() {
    const turn = ++asked
    try {
      const d = await read<PageInfo[]>(data.path + '/pages')
      if (turn === asked) [list, error] = [d, '']
    } catch (e) {
      if (!list) error = message(e)
    }
  }
  $effect(() => {
    data.pagesChanged
    if (!id) load()
  })

  async function create(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    try {
      await api('POST', data.path + '/pages', { id: form!.id, name: form!.name, access: form!.own ? 'private' : 'public' })
      go(`${base}/${form!.id}`)
      form = null
    } catch (err) {
      notify(message(err), 'error')
    }
    busy = false
  }
  const fresh = () => (form = { id: newID(), name: '', own: false })
</script>

<div class="min-h-0 flex-1 overflow-y-auto">
  <div class="max-w-4xl px-4 py-6 md:px-6">
    {#if id}
      {#key id}<PageView {data} {id} {base} {tasks} {canEdit} />{/key}
    {:else if error}
      <p role="alert">{error}</p>
      <Button class="mt-4" onclick={load}>{t('Coba lagi')}</Button>
    {:else if !list}
      <p class="hint" role="status">{t('Memuat…')}</p>
    {:else}
      {#if form}
        <form onsubmit={create} class="mb-6 grid gap-3 rounded-lg bg-card p-4">
          <Label>{t('Nama halaman')}<Input maxlength={80} required placeholder={t('Misalnya {0}', t('Catatan rapat'))} {@attach (el: HTMLElement) => el.focus()} onkeydown={(e) => e.key === 'Escape' && (form = null)} bind:value={form.name} /></Label>
          <Label class="flex min-h-11 items-center gap-2 font-normal"><Checkbox bind:checked={form.own} />{t('Hanya untuk saya, bisa dibagikan nanti')}</Label>
          <div class="flex gap-2">
            <Button type="submit" disabled={busy}>{t('Buat')}</Button>
            <Button variant="outline" disabled={busy} onclick={() => (form = null)}>{t('Batal')}</Button>
          </div>
        </form>
      {:else if !list.length}
        <div class="py-6">
          <h2>{t('Belum ada halaman')}</h2>
          <p class="hint mt-1 max-w-prose">{t('Halaman menyimpan catatan rapat, panduan, atau rencana di dekat tugasnya. Potongan teksnya bisa langsung dijadikan tugas.')}</p>
          {#if canEdit}<Button class="mt-4" onclick={fresh}>{t('Buat halaman')}</Button>{/if}
        </div>
      {:else if canEdit}
        <div class="mb-6 flex justify-end"><Button onclick={fresh}>{t('Halaman baru')}</Button></div>
      {/if}
      {#if list.length}
        <ul class="rows">
          {#each list as p (p.id)}
            <li>
              <a href={`${base}/${p.id}`} class="flex min-h-16 flex-wrap items-center justify-between gap-x-6 px-2 py-3 hover:bg-card">
                <span class="min-w-0 flex-1 basis-56"><span class="block font-semibold break-words">{p.name}</span><span class="hint">{p.creator || t('Mantan anggota')}, {time.format(p.updated_at)}</span></span>
                {#if p.locked || p.access === 'private'}<span class="hint">{[p.access === 'private' && t('Hanya untuk Anda'), p.locked && t('Terkunci')].filter(Boolean).join(', ')}</span>{/if}
              </a>
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
  </div>
</div>
