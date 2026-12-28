<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { Textarea } from '$lib/components/ui/textarea'
  import { ApiError, message, priorityNames, type IssueDetail, type Priority } from '../lib/api'
  import { byOrder, type ProjectData } from '../lib/project.svelte'
  import { session } from '../lib/state.svelte'
  import { setField } from '../lib/project.svelte'
  import { notify } from '../lib/notify'
  import * as Sheet from '$lib/components/ui/sheet'
  import Picker from './Picker.svelte'
  import StateSelect from './StateSelect.svelte'
  import { t } from '../lib/i18n.svelte'

  let { data, number, base, canEdit, close }: { data: ProjectData; number: number; base: string; canEdit: boolean; close: () => void } = $props()
  let saved = $state.raw<IssueDetail | null>(null)
  let title = $state('')
  let description = $state('')
  let conflict = $state(false)
  let error = $state('')
  let busy = $state(false)
  let sub = $state('')

  const issue = $derived(saved ? data.issues.get(saved.id) : undefined)
  const project = $derived(data.detail!.project)
  const dirty = $derived(!!saved && (title !== saved.title || description !== saved.description))
  const parent = $derived(issue?.parent_id ? data.issues.get(issue.parent_id) : undefined)
  const children = $derived(saved ? [...data.issues.values()].filter((i) => i.parent_id === saved!.id).sort(byOrder) : [])
  const canDelete = $derived(canEdit && (project.role === 'admin' || issue?.created_by === session.user?.id))

  // Dimuat saat dibuka, dan lagi setiap kali versinya berubah di tempat lain.
  $effect(() => {
    const version = issue?.version
    if (saved && version === saved.version) return
    let stale = false
    data.fetch(number).then(
      (d) => stale || adopt(d),
      (e) => {
        if (!stale && (!saved || (e instanceof ApiError && e.status === 404))) error = message(e)
      },
    )
    return () => (stale = true)
  })

  function adopt(d: IssueDetail) {
    const textChanged = !!saved && (d.title !== saved.title || d.description !== saved.description)
    if (saved && dirty && textChanged) {
      conflict = title !== d.title || description !== d.description
    } else if (!dirty) {
      title = d.title
      description = d.description
    }
    saved = d
  }

  async function save() {
    if (!saved || busy) return
    busy = true
    const changes: Partial<IssueDetail> = {}
    if (title !== saved.title) changes.title = title
    if (description !== saved.description) changes.description = description
    if (await data.edit(saved.id, changes)) {
      const d = await data.fetch(number).catch(() => null)
      if (d) {
        title = d.title
        description = d.description
        saved = d
      }
      conflict = false
      notify(t('Tersimpan.'))
    }
    busy = false
  }

  function loadLatest() {
    title = saved!.title
    description = saved!.description
    conflict = false
  }

  function leave() {
    if (dirty && !confirm(t('Perubahan judul atau deskripsi belum disimpan. Tutup tanpa menyimpan?'))) return
    close()
  }

  const toggle = (list: string[], id: string) => (list.includes(id) ? list.filter((x) => x !== id) : [...list, id])

  function setParent(el: HTMLInputElement) {
    const n = Number(el.value.replace(/^.*-/, ''))
    const target = [...data.issues.values()].find((i) => i.number === n)
    if (el.value.trim() && !target) data.error = t('Tugas induk tidak ditemukan.')
    else data.edit(issue!.id, { parent_id: target?.id ?? null })
    setField(el, parent ? `${project.identifier}-${parent.number}` : '')
  }

  async function addSub(e: SubmitEvent) {
    e.preventDefault()
    try {
      await data.create({ title: sub, parent_id: issue!.id })
      sub = ''
    } catch (err) {
      data.error = message(err)
    }
  }

  async function remove() {
    if (!confirm(t('Hapus {0}? Tindakan ini tidak dapat dibatalkan.', `${project.identifier}-${number}`))) return
    try {
      await data.delete(issue!.id)
      close()
    } catch (e) {
      data.error = message(e)
    }
  }
</script>

<!-- Panel ditutup oleh perpindahan alamat, sehingga perubahan yang belum disimpan sempat ditanyakan. -->
<Sheet.Root bind:open={() => true, (open) => open || leave()}>
<Sheet.Content showCloseButton={false} class="w-full! max-w-2xl! gap-0 overflow-y-auto border-l-0! text-base">
  <div class="sticky top-0 z-10 flex items-center gap-2 border-b border-border bg-card px-4 py-2">
    <Sheet.Title class="hint font-normal tabular-nums"><span class="sr-only">{t('Detail tugas')} </span>{project.identifier}-{number}</Sheet.Title>
    <span class="ml-auto"></span>
    {#if issue && canDelete}<Button variant="destructive" onclick={remove}>{t('Hapus')}</Button>{/if}
    <Button variant="outline" onclick={leave}>{t('Tutup')}</Button>
  </div>
  {#if error}
    <p role="alert" class="p-6">{error}</p>
  {:else if saved && !issue}
    <p role="alert" class="p-6">{t('Tugas ini sudah dihapus.')}</p>
  {:else if issue}
    <div class="space-y-5 p-4">
      {#if conflict}
        <div role="alert" class="rounded-lg border border-destructive p-3 text-sm">
          <p>{t('Orang lain baru saja mengubah teks tugas ini. Tulisan Anda belum disimpan.')}</p>
          <div class="mt-2 flex flex-wrap gap-2">
            <Button variant="outline" onclick={loadLatest}>{t('Pakai versi terbaru')}</Button>
            <Button variant="outline" onclick={() => (conflict = false)}>{t('Tetap pakai tulisan saya')}</Button>
          </div>
        </div>
      {/if}
      <Label>{t('Judul')}<Textarea class="min-h-11" rows={1} maxlength={250} disabled={!canEdit} bind:value={title}></Textarea></Label>
      <Label>{t('Deskripsi')}<Textarea class="min-h-32" maxlength={20000} disabled={!canEdit} bind:value={description}></Textarea></Label>
      {#if dirty}
        <div class="flex gap-2">
          <Button disabled={busy || conflict || !title.trim()} onclick={save}>{busy ? t('Menyimpan…') : t('Simpan')}</Button>
          <Button variant="outline" disabled={busy} onclick={loadLatest}>{t('Batalkan')}</Button>
        </div>
      {/if}

      <div class="grid gap-4 border-t border-border pt-4 sm:grid-cols-2">
        <div class="grid gap-1.5"><span class="text-sm font-medium">Status</span><StateSelect {data} {issue} disabled={!canEdit} /></div>
        <Label>
          {t('Prioritas')}
          <NativeSelect disabled={!canEdit} value={issue.priority} onValueChange={(v) => data.edit(issue.id, { priority: v as Priority })}>
            {#each Object.entries(priorityNames) as [id, name] (id)}<option value={id}>{t(name)}</option>{/each}
          </NativeSelect>
        </Label>
        <Label>{t('Mulai')}<Input type="date" max={issue.due_date} disabled={!canEdit} value={issue.start_date ?? ''} onchange={(e) => data.edit(issue.id, { start_date: e.currentTarget.value || null })} /></Label>
        <Label>{t('Tenggat')}<Input type="date" min={issue.start_date} disabled={!canEdit} value={issue.due_date ?? ''} onchange={(e) => data.edit(issue.id, { due_date: e.currentTarget.value || null })} /></Label>
        <Label>{t('Poin')}<Input type="number" min="0" max="999" disabled={!canEdit} value={issue.estimate ?? ''} onchange={(e) => e.currentTarget.checkValidity() && data.edit(issue.id, { estimate: e.currentTarget.value === '' ? null : +e.currentTarget.value })} /></Label>
        <Label>{t('Tugas induk')}<Input placeholder={t('Misalnya {0}', project.identifier + '-1')} disabled={!canEdit} value={parent ? `${project.identifier}-${parent.number}` : ''} onchange={(e) => setParent(e.currentTarget)} /></Label>
      </div>
      {#if parent}<p class="text-sm">{t('Bagian dari')} <a class="link" href={`${base}/${parent.number}`}>{parent.title}</a></p>{/if}

      <div class="grid gap-4 sm:grid-cols-2">
        <Picker label={t('Penanggung jawab')} empty={t('Belum ditugaskan')} options={data.detail!.people.map((p) => ({ id: p.user_id, name: p.name }))} selected={issue.assignees} disabled={!canEdit} toggle={(id) => data.edit(issue.id, { assignees: toggle(issue.assignees, id) })} />
        {#if data.detail!.labels.length}
          <Picker label="Label" empty={t('Belum ada label')} options={data.detail!.labels} selected={issue.labels} disabled={!canEdit} toggle={(id) => data.edit(issue.id, { labels: toggle(issue.labels, id) })} />
        {/if}
      </div>

      <section class="border-t border-border pt-4">
        <h2>{t('Subtugas')}</h2>
        {#each children as c (c.id)}
          <div class="flex min-h-11 items-center gap-2 border-b border-border">
            <a class="min-w-0 flex-1 truncate py-2" href={`${base}/${c.number}`}>{c.title}</a><StateSelect {data} issue={c} disabled={!canEdit} />
          </div>
        {/each}
        {#if canEdit}
          <form onsubmit={addSub} class="mt-2 flex items-end gap-2">
            <Input aria-label={t('Judul subtugas')} placeholder={t('Subtugas baru')} maxlength={250} required bind:value={sub} /><Button type="submit" variant="outline">{t('Tambah')}</Button>
          </form>
        {:else if !children.length}<p class="hint mt-1">{t('Belum ada subtugas.')}</p>{/if}
      </section>
    </div>
  {:else}
    <p class="hint p-6" role="status">{t('Memuat…')}</p>
  {/if}
</Sheet.Content>
</Sheet.Root>
