<script lang="ts">
  import { untrack } from 'svelte'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { api, ApiError, message, read, type Page } from '../lib/api'
  import { locale, t } from '../lib/i18n.svelte'
  import { inbox, markRead } from '../lib/inbox.svelte'
  import { notify } from '../lib/notify'
  import type { ProjectData } from '../lib/project.svelte'
  import { go, session, unsaved } from '../lib/state.svelte'

  let { data, id, base, tasks, canEdit }: { data: ProjectData; id: string; base: string; tasks: string; canEdit: boolean } = $props()
  let saved = $state.raw<Page | null>(null)
  let name = $state('')
  let body = $state('')
  let editing = $state(false)
  let editorKey = $state(0)
  let conflict = $state(false)
  let error = $state('')
  let busy = $state(false)

  const path = $derived(`${data.path}/pages/${id}`)
  const mine = $derived(saved?.created_by === session.user?.id)
  const manages = $derived(canEdit && (mine || data.detail!.project.role === 'admin'))
  const mayWrite = $derived(canEdit && !saved?.locked)
  const dirty = $derived(!!saved && (name !== saved.name || body !== saved.body))
  const time = $derived(new Intl.DateTimeFormat(locale(), { dateStyle: 'medium', timeStyle: 'short' }))

  let asked = 0
  async function load() {
    const turn = ++asked
    try {
      const d = await read<Page>(path)
      // Jawaban yang tiba saat menyimpan diabaikan, dan diminta lagi sesudahnya.
      if (turn === asked && !busy) adopt(d)
    } catch (e) {
      if (turn !== asked) return
      if (e instanceof ApiError && e.status === 404) error = t('Halaman ini sudah dihapus atau tidak dibagikan kepada Anda.')
      else if (!saved) error = message(e)
    }
  }
  $effect(() => {
    data.pagesChanged
    if (!busy) untrack(load)
  })

  function adopt(d: Page) {
    error = ''
    if (saved && d.version <= saved.version) return
    if (!saved) {
      editing = canEdit && !d.locked && !d.body // halaman baru langsung bisa ditulisi
      ;({ name, body } = d)
    } else if (!dirty) {
      if (body !== d.body) editorKey++ // editor yang terbuka memakai isi terbaru
      ;({ name, body } = d)
      if (d.locked) editing = false
    } else if (d.name !== saved.name || d.body !== saved.body) conflict = name !== d.name || body !== d.body
    saved = d
  }

  $effect(() => {
    if (saved && inbox.unread && inbox.visible) markRead({ page_id: id }).catch(() => {})
  })
  $effect(() => {
    unsaved.on = dirty
    return () => (unsaved.on = false)
  })

  async function change(changes: Partial<Page>, done: string) {
    busy = true
    let ok = false
    try {
      saved = await api<Page>('PATCH', path, { ...changes, version: saved!.version })
      ok = true
      notify(done)
    } catch (e) {
      notify(message(e), 'error')
    }
    busy = false
    return ok
  }

  async function save(stay = false) {
    if (busy || conflict || !name.trim()) return
    if (dirty) {
      const sent = { name, body }
      if (!(await change({ ...(name !== saved!.name && { name }), ...(body !== saved!.body && { body }) }, t('Tersimpan.')))) return
      // Yang diketik selama menunggu tetap dianggap belum disimpan.
      if (name === sent.name) name = saved!.name
      if (body === sent.body) body = saved!.body
    }
    if (!stay && !dirty) editing = false
  }

  function discard() {
    ;({ name, body } = saved!)
    conflict = false
    editing = false
  }

  async function remove() {
    if (!confirm(t('Hapus halaman {0}? Tindakan ini tidak dapat dibatalkan.', saved!.name))) return
    try {
      await api('DELETE', path)
      unsaved.on = false
      go(base)
    } catch (e) {
      notify(message(e), 'error')
    }
  }

  function onkeydown(e: KeyboardEvent) {
    if (!editing || e.key.toLowerCase() !== 's' || !(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return
    e.preventDefault()
    save(true)
  }
</script>

<svelte:window {onkeydown} />

<a class="link inline-flex min-h-11 items-center text-sm" href={base}>{t('Semua halaman')}</a>
{#if error}<p role="alert" class="mt-2">{error}</p>{/if}
{#if !saved}
  {#if !error}<p class="hint mt-2" role="status">{t('Memuat…')}</p>{/if}
{:else if editing}
  <div class="mt-2 space-y-4">
    {#if conflict}
      <div role="alert" class="rounded-lg border border-destructive p-3 text-sm">
        <p>{t('Orang lain baru saja mengubah halaman ini. Tulisan Anda belum disimpan.')}</p>
        <div class="mt-2 flex flex-wrap gap-2">
          <Button variant="outline" onclick={discard}>{t('Pakai versi terbaru')}</Button>
          <Button variant="outline" onclick={() => (conflict = false)}>{t('Tetap pakai tulisan saya')}</Button>
        </div>
      </div>
    {/if}
    <Label>{t('Nama halaman')}<Input maxlength={80} bind:value={name} /></Label>
    {#await import('./PageEditor.svelte')}
      <p class="hint" role="status">{t('Memuat…')}</p>
    {:then m}
      {#key editorKey}<m.default {data} {tasks} value={body} onchange={(v) => (body = v)} />{/key}
    {:catch}
      <p role="alert" class="text-sm text-destructive">{t('Editor tidak dapat dimuat. Periksa koneksi Anda.')}</p>
    {/await}
    <div class="sticky bottom-0 -mx-1 flex items-center gap-2 bg-background px-1 py-3">
      <Button disabled={busy || conflict || !dirty || !name.trim()} onclick={() => save()}>{busy ? t('Menyimpan…') : t('Simpan')}</Button>
      <Button variant="outline" disabled={busy} onclick={discard}>{dirty ? t('Batalkan') : t('Selesai')}</Button>
    </div>
  </div>
{:else}
  <div class="flex flex-wrap items-start justify-between gap-x-6 gap-y-2">
    <div class="min-w-0 flex-1 basis-56">
      <h2 class="text-2xl break-words">{saved.name}</h2>
      <p class="hint">{saved.creator || t('Mantan anggota')}, {time.format(saved.updated_at)}{saved.access === 'private' ? ', ' + t('Hanya untuk Anda') : ''}{saved.locked ? ', ' + t('Terkunci') : ''}</p>
    </div>
    {#if mayWrite && !error}<Button onclick={() => (editing = true)}>{t('Ubah halaman')}</Button>{/if}
  </div>
  {#if manages && !error}
    <div class="-ml-2 flex flex-wrap">
      <button class="text-action" disabled={busy} onclick={() => change({ locked: !saved!.locked }, saved!.locked ? t('Kunci dibuka.') : t('Halaman dikunci.'))}>{saved.locked ? t('Buka kunci') : t('Kunci')}</button>
      {#if mine}<button class="text-action" disabled={busy} onclick={() => change({ access: saved!.access === 'private' ? 'public' : 'private' }, saved!.access === 'private' ? t('Halaman dibagikan.') : t('Sekarang hanya Anda yang dapat melihatnya.'))}>{saved.access === 'private' ? t('Bagikan ke proyek') : t('Jadikan pribadi')}</button>{/if}
      <button class="text-action" disabled={busy} onclick={remove}>{t('Hapus')}</button>
    </div>
  {/if}
  {#if saved.body}
    <!-- Sudah dibersihkan server, lihat internal/api/html.go. -->
    <div class="prose mt-6">{@html saved.body}</div>
  {:else}<p class="hint mt-6">{t('Halaman ini masih kosong.')}</p>{/if}
{/if}
