<script lang="ts">
  import XIcon from '@lucide/svelte/icons/x'
  import { Button } from '$lib/components/ui/button'
  import { Checkbox } from '$lib/components/ui/checkbox'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { api, message, type Layout, type SavedView } from '../lib/api'
  import { chosen, fieldNames, fields, tidy, type Filters, type Options, type ViewSettings } from '../lib/filter'
  import { t } from '../lib/i18n.svelte'
  import { notify } from '../lib/notify'
  import type { ProjectData } from '../lib/project.svelte'
  import { session } from '../lib/state.svelte'

  let {
    data,
    base,
    options,
    filters = $bindable(),
    settings,
    layout,
    view,
    changed,
    open,
    reset,
  }: {
    data: ProjectData
    base: string
    options: Options
    filters: Filters
    settings: ViewSettings
    layout: Layout
    view: SavedView | undefined
    changed: boolean
    /** Membuka tampilan sesuai isi yang tersimpan. Tanpa ID, perpindahannya dilakukan tautan. */
    open: (id?: string) => void
    reset: () => void
  } = $props()
  let form = $state<{ id: string; name: string; shared: boolean } | null>(null)
  let busy = $state(false)

  const role = $derived(data.detail!.project.role)
  const mine = $derived(view?.created_by === session.user?.id)
  const mayChange = $derived(mine || role === 'admin')
  const active = $derived(fields.flatMap((f) => (chosen(options, filters, f).length ? [{ f, names: chosen(options, filters, f).map((o) => o.name) }] : [])))
  const path = $derived(data.path + '/views')

  async function run(done: string, fn: () => Promise<unknown>) {
    busy = true
    try {
      await fn()
      form = null
      notify(done)
    } catch (e) {
      notify(message(e), 'error')
    }
    busy = false
  }

  const send = (id: string, body: { name: string; access: string; layout: Layout; filters: ViewSettings }) =>
    api<{ id: string }>(id ? 'PATCH' : 'POST', id ? `${path}/${id}` : path, { ...body, filters: tidy(body.filters) })

  function save(e: SubmitEvent) {
    e.preventDefault()
    const { id, name, shared } = form!
    const access = shared ? 'public' : 'private'
    run(t('Tampilan disimpan.'), async () => {
      // Mengubah nama tidak ikut menyimpan saringan yang sedang dicoba.
      const saved = await send(id, id ? { name, access, layout: view!.layout, filters: view!.filters } : { name, access, layout, filters: settings })
      await data.loadDetail()
      if (!id) open(saved.id)
    })
  }

  const update = (v: SavedView) =>
    run(t('Tampilan diperbarui.'), async () => {
      await send(v.id, { name: v.name, access: v.access, layout, filters: settings })
      await data.loadDetail()
    })

  const remove = (v: SavedView) =>
    confirm(t('Hapus tampilan {0}? Tugasnya tidak ikut terhapus.', v.name)) &&
    run(t('Tampilan dihapus.'), async () => {
      await api('DELETE', `${path}/${v.id}`)
      await data.loadDetail()
      reset()
    })
</script>

{#if data.detail!.views.length}
  <nav class="flex items-center gap-1 overflow-x-auto px-3 pb-2 md:px-5" aria-label={t('Tampilan tersimpan')}>
    <button class="view-item" aria-current={!view && !active.length && !filters.query ? 'true' : undefined} onclick={reset}>{t('Semua tugas')}</button>
    {#each data.detail!.views as v (v.id)}
      <a class="view-item" href={`${base}/views/${v.id}`} aria-current={v.id === view?.id ? 'true' : undefined} onclick={() => open()}>{v.name}</a>
    {/each}
  </nav>
{/if}

{#if form}
  <form onsubmit={save} class="mx-4 mb-3 flex flex-wrap items-end gap-3 rounded-lg bg-card p-4 md:mx-6">
    <Label class="min-w-0 flex-1 basis-56">{t('Nama tampilan')}<Input maxlength={80} required placeholder={t('Misalnya {0}', t('Tugas saya minggu ini'))} {@attach (el: HTMLElement) => el.focus()} onkeydown={(e) => e.key === 'Escape' && (form = null)} bind:value={form.name} /></Label>
    {#if role !== 'guest' && (!form.id || mine)}<Label class="flex min-h-11 items-center gap-2 font-normal"><Checkbox bind:checked={form.shared} />{t('Bagikan ke semua orang di proyek')}</Label>{/if}
    <div class="flex gap-2">
      <Button type="submit" disabled={busy}>{t('Simpan')}</Button>
      <Button variant="outline" disabled={busy} onclick={() => (form = null)}>{t('Batal')}</Button>
    </div>
  </form>
{:else if active.length || filters.query?.trim() || view}
  <div class="flex flex-wrap items-center gap-x-2 gap-y-1 px-4 pb-2 md:px-6">
    {#each active as { f, names } (f)}
      <button class="chip" aria-label={t('Hapus saringan {0}', t(fieldNames[f]))} onclick={() => (filters = { ...filters, [f]: undefined })}>
        <span class="truncate"><span class="text-muted-foreground">{t(fieldNames[f])}:</span> {names.join(', ')}</span><XIcon class="size-4 shrink-0" aria-hidden="true" />
      </button>
    {/each}
    <span class="-ml-1 flex flex-wrap">
      {#if view && mayChange}
        {#if changed}<button class="text-action text-foreground!" disabled={busy} onclick={() => update(view!)}>{t('Simpan perubahan')}</button>{/if}
        <button class="text-action" disabled={busy} onclick={() => (form = { id: view!.id, name: view!.name, shared: view!.access === 'public' })}>{t('Ubah nama')}</button>
        <button class="text-action" disabled={busy} onclick={() => remove(view!)}>{t('Hapus tampilan')}</button>
      {/if}
      {#if !view || changed}<button class="text-action" onclick={() => (form = { id: '', name: '', shared: false })}>{t('Simpan sebagai tampilan')}</button>{/if}
      {#if !view}<button class="text-action" onclick={reset}>{t('Hapus saringan')}</button>{/if}
    </span>
  </div>
{/if}
