<script lang="ts">
  import * as Card from '$lib/components/ui/card'
  import { Button, buttonVariants } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { Textarea } from '$lib/components/ui/textarea'
  import { api, download, groupNames, message, read, roleNames, type Group, type Label as LabelData, type Member, type Role, type State } from '../lib/api'
  import { cn } from '$lib/utils'
  import { setField, type ProjectData } from '../lib/project.svelte'
  import { notify } from '../lib/notify'
  import { go, loadProjects } from '../lib/state.svelte'
  import { t } from '../lib/i18n.svelte'

  let { data, slug }: { data: ProjectData; slug: string } = $props()
  const detail = $derived(data.detail!)
  const admin = $derived(detail.project.role === 'admin')
  const canLabel = $derived(detail.project.role !== 'guest')
  // svelte-ignore state_referenced_locally
  let form = $state({ ...data.detail!.project })
  let fresh = $state<{ name: string; color: string; group: Group }>({ name: '', color: '#6b6b68', group: 'started' })
  let label = $state({ name: '', color: '#c2452a' })
  let members = $state<Member[]>([])
  let person = $state('')
  let personRole = $state<Role>('member')
  let busy = $state(false)

  const addable = $derived(members.filter((m) => !detail.people.some((p) => p.user_id === m.user_id && p.explicit)))
  // svelte-ignore state_referenced_locally
  read<{ members: Member[] }>('/workspaces/' + data.detail!.project.workspace_id).then((r) => (members = r.members), () => {})

  async function run(done: string, fn: () => Promise<unknown>) {
    busy = true
    try {
      await fn()
      notify(done)
    } catch (e) {
      notify(message(e), 'error')
    }
    await data.loadDetail().catch(() => {})
    busy = false
  }

  function saveProject(e: SubmitEvent) {
    e.preventDefault()
    run(t('Proyek disimpan.'), async () => {
      const { name, identifier, description, network_type } = form
      await api('PATCH', data.path, { name, identifier, description, network_type })
      const moved = identifier !== detail.project.identifier
      await loadProjects(detail.project.workspace_id)
      if (moved) go(`/w/${slug}/${identifier}/settings`, true)
    })
  }

  const saveState = (s: State, changes: Partial<State>) => {
    const { name, color, group } = { ...s, ...changes }
    return run(t('Status disimpan.'), () => api('PATCH', `${data.path}/states/${s.id}`, { name, color, group }))
  }
  const saveLabel = (l: LabelData, changes: Partial<LabelData>) => {
    const { name, color } = { ...l, ...changes }
    return run(t('Label disimpan.'), () => api('PATCH', `${data.path}/labels/${l.id}`, { name, color }))
  }

  /** Setelah disimpan atau ditolak, isian selalu menampilkan nama yang ada di server. */
  async function rename(el: HTMLInputElement, save: (name: string) => Promise<void>, current: () => string | undefined) {
    await save(el.value)
    setField(el, current() ?? '')
  }

  function shift(i: number, by: number) {
    const ids = detail.states.map((s) => s.id)
    ;[ids[i], ids[i + by]] = [ids[i + by], ids[i]]
    run(t('Urutan disimpan.'), () => api('PUT', data.path + '/states/order', { ids }))
  }

  async function save(format: string) {
    busy = true
    try {
      await download(`${data.path}/export?format=${format}`)
    } catch (e) {
      notify(e instanceof TypeError ? t('Unduhan terputus. Coba lagi.') : message(e), 'error')
    }
    busy = false
  }

  async function removeProject() {
    if (prompt(t('Semua tugas di proyek ini akan dihapus permanen. Ketik {0} untuk melanjutkan.', detail.project.identifier)) !== detail.project.identifier) return
    const ws = detail.project.workspace_id
    busy = true
    try {
      await api('DELETE', data.path)
      data.close()
      await loadProjects(ws)
      go('/w/' + slug, true)
    } catch (e) {
      notify(message(e), 'error')
    }
    busy = false
  }
</script>

<div class="min-h-0 flex-1 overflow-y-auto">
  <div class="max-w-4xl space-y-10 px-4 py-6 md:px-6">
    {#if admin}
      <Card.Root><Card.Content><form onsubmit={saveProject} class="grid gap-4 sm:grid-cols-2">
        <h2 class="sm:col-span-2">{t('Umum')}</h2>
        <Label>{t('Nama')}<Input maxlength={80} required bind:value={form.name} /></Label>
        <Label>{t('Kode tugas')}<Input pattern="[A-Z][A-Z0-9]*" title={t('Huruf besar atau angka, diawali huruf')} maxlength={10} required bind:value={form.identifier} /></Label>
        <Label class="sm:col-span-2">{t('Deskripsi')}<Textarea rows={2} maxlength={500} bind:value={form.description}></Textarea></Label>
        <Label>
          {t('Siapa yang dapat membuka')}
          <NativeSelect bind:value={form.network_type}><option value="public">{t('Semua anggota ruang kerja')}</option><option value="private">{t('Hanya orang yang ditambahkan')}</option></NativeSelect>
        </Label>
        <div class="flex items-end"><Button type="submit" disabled={busy}>{t('Simpan')}</Button></div>
      </form></Card.Content></Card.Root>
    {/if}

    <section>
      <h2>Status</h2>
      <ul class="rows mt-3">
        {#each detail.states as s, i (s.id)}
          <li class="flex flex-wrap items-center gap-2 px-3 py-2">
            <input type="color" class="size-11" aria-label={t('Warna {0}', s.name)} value={s.color} disabled={!admin || busy} onchange={(e) => saveState(s, { color: e.currentTarget.value })} />
            <Input class="min-w-0 flex-1 basis-32" aria-label={t('Nama status {0}', s.name)} maxlength={80} value={s.name} disabled={!admin || busy} onchange={(e) => rename(e.currentTarget, (name) => saveState(s, { name }), () => detail.states.find((x) => x.id === s.id)?.name)} />
            <NativeSelect class="w-auto" aria-label={t('Kelompok {0}', s.name)} value={s.group} disabled={!admin || busy} onValueChange={(v) => saveState(s, { group: v as Group })}>
              {#each Object.entries(groupNames) as [id, name] (id)}<option value={id}>{t(name)}</option>{/each}
            </NativeSelect>
            {#if admin}
              <Button variant="outline" class="px-3!" aria-label={t('Naikkan {0}', s.name)} disabled={busy || i === 0} onclick={() => shift(i, -1)}>↑</Button>
              <Button variant="outline" class="px-3!" aria-label={t('Turunkan {0}', s.name)} disabled={busy || i === detail.states.length - 1} onclick={() => shift(i, 1)}>↓</Button>
              <Button variant="destructive" aria-label={t('Hapus status {0}', s.name)} disabled={busy} onclick={() => run(t('Status dihapus.'), () => api('DELETE', `${data.path}/states/${s.id}`))}>{t('Hapus')}</Button>
            {/if}
          </li>
        {/each}
      </ul>
      {#if admin}
        <form class="mt-3 flex flex-wrap items-center gap-2" onsubmit={(e) => { e.preventDefault(); run(t('Status ditambahkan.'), async () => { await api('POST', data.path + '/states', fresh); fresh.name = '' }) }}>
          <input type="color" class="size-11" aria-label={t('Warna status baru')} bind:value={fresh.color} />
          <Input class="min-w-0 flex-1 basis-32" aria-label={t('Nama status baru')} placeholder={t('Status baru')} maxlength={80} required bind:value={fresh.name} />
          <NativeSelect class="w-auto" aria-label={t('Kelompok status baru')} bind:value={fresh.group}>
            {#each Object.entries(groupNames) as [id, name] (id)}<option value={id}>{t(name)}</option>{/each}
          </NativeSelect>
          <Button type="submit" variant="outline" disabled={busy}>{t('Tambah status')}</Button>
        </form>
      {/if}
    </section>

    <section>
      <h2>Label</h2>
      {#if detail.labels.length}
        <ul class="rows mt-3">
          {#each detail.labels as l (l.id)}
            <li class="flex items-center gap-2 px-3 py-2">
              <input type="color" class="size-11" aria-label={t('Warna {0}', l.name)} value={l.color} disabled={!canLabel || busy} onchange={(e) => saveLabel(l, { color: e.currentTarget.value })} />
              <Input class="min-w-0 flex-1" aria-label={t('Nama label {0}', l.name)} maxlength={80} value={l.name} disabled={!canLabel || busy} onchange={(e) => rename(e.currentTarget, (name) => saveLabel(l, { name }), () => detail.labels.find((x) => x.id === l.id)?.name)} />
              {#if canLabel}<Button variant="destructive" aria-label={t('Hapus label {0}', l.name)} disabled={busy} onclick={() => confirm(t('Hapus label {0} dari semua tugas?', l.name)) && run(t('Label dihapus.'), () => api('DELETE', `${data.path}/labels/${l.id}`))}>{t('Hapus')}</Button>{/if}
            </li>
          {/each}
        </ul>
      {/if}
      {#if canLabel}
        <form class="mt-3 flex items-center gap-2" onsubmit={(e) => { e.preventDefault(); run(t('Label ditambahkan.'), async () => { await api('POST', data.path + '/labels', label); label.name = '' }) }}>
          <input type="color" class="size-11" aria-label={t('Warna label baru')} bind:value={label.color} />
          <Input class="min-w-0 flex-1" aria-label={t('Nama label baru')} placeholder={t('Label baru')} maxlength={80} required bind:value={label.name} />
          <Button type="submit" variant="outline" disabled={busy}>{t('Tambah label')}</Button>
        </form>
      {/if}
    </section>

    <section>
      <h2>{t('Orang di proyek ini')}</h2>
      <ul class="rows mt-3">
        {#each detail.people as p (p.user_id)}
          <li class="flex min-h-14 items-center gap-3 px-4 py-2">
            <span class="min-w-0 flex-1 truncate">{p.name}</span>
            <span class="hint">{t(roleNames[p.role])}{p.explicit ? '' : ' ' + t('(dari ruang kerja)')}</span>
            {#if admin && p.explicit}<Button variant="destructive" aria-label={t('Hapus akses {0}', p.name)} disabled={busy} onclick={() => run(t('Akses dihapus.'), () => api('DELETE', `${data.path}/members/${p.user_id}`))}>{t('Hapus akses')}</Button>{/if}
          </li>
        {/each}
      </ul>
      {#if admin && addable.length}
        <form class="mt-3 flex flex-wrap items-center gap-2" onsubmit={(e) => { e.preventDefault(); run(t('Akses ditambahkan.'), async () => { await api('PUT', `${data.path}/members/${person}`, { role: personRole }); person = '' }) }}>
          <NativeSelect class="w-auto min-w-0 flex-1" aria-label={t('Orang')} required bind:value={person}>
            <option value="" disabled>{t('Pilih anggota ruang kerja')}</option>
            {#each addable as m (m.user_id)}<option value={m.user_id}>{m.name}</option>{/each}
          </NativeSelect>
          <NativeSelect class="w-auto" aria-label={t('Role proyek')} bind:value={personRole}>
            <option value="member">{t('Anggota')}</option><option value="guest">{t('Tamu (melihat dan berkomentar)')}</option><option value="admin">Admin</option>
          </NativeSelect>
          <Button type="submit" variant="outline" disabled={busy}>{t('Tambahkan')}</Button>
        </form>
      {/if}
    </section>

    <section>
      <h2>{t('Impor dan ekspor')}</h2>
      <p class="hint mt-1 max-w-prose">{t('CSV untuk dibuka di Excel. JSON lebih lengkap: termasuk komentar dan format teks. Lampiran dan halaman tidak ikut.')}</p>
      <div class="mt-3 flex flex-wrap gap-2">
        {#each ['csv', 'json'] as f (f)}<Button variant="outline" disabled={busy} onclick={() => save(f)}>{t('Unduh {0}', f.toUpperCase())}</Button>{/each}
        {#if canLabel}<a class={cn(buttonVariants({ variant: 'outline' }))} href={`/w/${slug}/${detail.project.identifier}/import`}>{t('Impor dari CSV')}</a>{/if}
      </div>
    </section>

    {#if admin}
      <section class="border-t border-border pt-6"><Button variant="destructive" disabled={busy} onclick={removeProject}>{t('Hapus proyek')}</Button></section>
    {/if}
  </div>
</div>
