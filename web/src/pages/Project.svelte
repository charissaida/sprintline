<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { onDestroy } from 'svelte'
  import { message, priorityNames, type Project, type Workspace } from '../lib/api'
  import { notify } from '../lib/notify'
  import { ProjectData } from '../lib/project.svelte'
  import { go } from '../lib/state.svelte'
  import ListView from '../project/ListView.svelte'
  import Progress from '../project/Progress.svelte'
  import { t, type Key } from '../lib/i18n.svelte'

  let { project, workspace, sub }: { project: Project; workspace: Workspace; sub: string } = $props()
  // svelte-ignore state_referenced_locally
  const data = new ProjectData(project.id)
  onDestroy(() => data.close())
  $effect(() => {
    if (!data.error) return
    notify(data.error, 'error')
    data.error = ''
  })

  type View = 'list' | 'board' | 'table'
  const views: Record<View, Key> = { list: 'Daftar', board: 'Papan', table: 'Tabel' }
  const base = $derived(`/w/${workspace.slug}/${project.identifier}`)
  // Tampilan terakhir diingat, dan tetap terlihat di belakang detail tugas.
  let last = $state<View>((localStorage.getItem('view') as View) || 'list')
  $effect.pre(() => {
    if (sub in views) localStorage.setItem('view', (last = sub as View))
  })
  const pages: Record<string, Key> = { sprints: 'Sprint', modules: 'Modul' }
  const page = $derived(sub === 'settings' || sub in pages ? sub : '')
  const number = $derived(/^\d+$/.test(sub) ? Number(sub) : 0)
  const canEdit = $derived((data.detail?.project.role ?? 'guest') !== 'guest')

  let query = $state('')
  let priority = $state('')
  let assignee = $state('')
  let cycle = $state('')
  let module = $state('')
  // Sprint atau modul yang sedang dipilih bisa saja dihapus orang lain.
  const inCycle = $derived(cycle === 'none' || data.detail?.cycles.some((c) => c.id === cycle) ? cycle : '')
  const inModule = $derived(module === 'none' || data.detail?.modules.some((m) => m.id === module) ? module : '')

  function show(only: { cycle?: string; module?: string }) {
    query = priority = assignee = ''
    cycle = only.cycle ?? ''
    module = only.module ?? ''
    go(base + '/list')
  }
  const filtered = $derived.by(() => {
    const q = query.trim().toLowerCase()
    const code = project.identifier.toLowerCase() + '-'
    return [...data.issues.values()].filter(
      (i) =>
        (!q || i.title.toLowerCase().includes(q) || (code + i.number).includes(q)) &&
        (!priority || i.priority === priority) &&
        (!assignee || (assignee === 'none' ? !i.assignees.length : i.assignees.includes(assignee))) &&
        (!inCycle || (i.cycle_id ?? 'none') === inCycle) &&
        (!inModule || (i.module_id ?? 'none') === inModule),
    )
  })

  let adding = $state(false)
  let title = $state('')
  let stateID = $state('')
  let busy = $state(false)
  async function add(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    try {
      // Tugas baru masuk ke sprint dan modul yang sedang disaring, agar langsung terlihat.
      const id = (v: string) => (v && v !== 'none' ? v : null)
      await data.create({ title, cycle_id: id(inCycle), module_id: id(inModule), ...(stateID && { state_id: stateID }) })
      title = ''
    } catch (err) {
      data.error = message(err)
    }
    busy = false
  }
  const focus = (el: HTMLElement) => el.focus()
</script>

<main class="flex min-h-0 flex-1 flex-col">
  <div class="px-4 pt-4 md:px-6 md:pt-6">
    <div class="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
      <div class="min-w-0 max-w-full">
        <a class="hint hover:text-foreground hover:underline" href={'/w/' + workspace.slug}>{workspace.name}</a>
        <h1 class="truncate pb-1">{data.detail?.project.name ?? project.name}</h1>
      </div>
      {#if data.loaded}<Progress {data} />{/if}
    </div>
    <nav class="mt-2 -mx-1 flex overflow-x-auto border-b border-border" aria-label={t('Tampilan proyek')}>
      {#each Object.entries(views) as [id, name] (id)}
        <a class="tab" href={`${base}/${id}`} aria-current={!page && last === id ? 'page' : undefined}>{t(name)}</a>
      {/each}
      {#each Object.entries(pages) as [id, name] (id)}
        <a class="tab" href={`${base}/${id}`} aria-current={page === id ? 'page' : undefined}>{t(name)}</a>
      {/each}
      <a class="tab ml-auto" href={base + '/settings'} aria-current={page === 'settings' ? 'page' : undefined}>{t('Pengaturan')}</a>
    </nav>
  </div>

  {#if data.failed}
    <p role="alert" class="p-6">{data.failed} <a class="link" href={'/w/' + workspace.slug}>{t('Lihat proyek lain')}</a></p>
  {:else if !data.loaded || !data.detail}
    <p class="hint p-6" role="status">{t('Memuat…')}</p>
  {:else if page === 'sprints'}
    {#await import('../project/Cycles.svelte') then m}<m.default {data} {canEdit} show={(id) => show({ cycle: id })} />{/await}
  {:else if page === 'modules'}
    {#await import('../project/Modules.svelte') then m}<m.default {data} {canEdit} show={(id) => show({ module: id })} />{/await}
  {:else if page}
    {#await import('../project/Settings.svelte') then m}<m.default {data} slug={workspace.slug} />{/await}
  {:else}
    <div class="flex flex-wrap items-center gap-2 px-4 py-3 md:px-6">
      <Input class="min-w-0 flex-1 basis-40 sm:max-w-xs" type="search" aria-label={t('Cari tugas')} placeholder={t('Cari judul atau kode')} bind:value={query} />
      <NativeSelect class="w-auto max-w-36" aria-label={t('Saring prioritas')} bind:value={priority}>
        <option value="">{t('Prioritas')}</option>
        {#each Object.entries(priorityNames) as [id, name] (id)}<option value={id}>{t(name)}</option>{/each}
      </NativeSelect>
      <NativeSelect class="w-auto max-w-36" aria-label={t('Saring penanggung jawab')} bind:value={assignee}>
        <option value="">{t('Orang')}</option>
        <option value="none">{t('Belum ditugaskan')}</option>
        {#each data.detail.people as p (p.user_id)}<option value={p.user_id}>{p.name}</option>{/each}
      </NativeSelect>
      {#if data.detail.cycles.length}
        <NativeSelect class="w-auto max-w-36" aria-label={t('Saring sprint')} bind:value={() => inCycle, (v) => (cycle = v)}>
          <option value="">Sprint</option>
          <option value="none">{t('Tanpa sprint')}</option>
          {#each data.detail.cycles as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
        </NativeSelect>
      {/if}
      {#if data.detail.modules.length}
        <NativeSelect class="w-auto max-w-36" aria-label={t('Saring modul')} bind:value={() => inModule, (v) => (module = v)}>
          <option value="">{t('Modul')}</option>
          <option value="none">{t('Tanpa modul')}</option>
          {#each data.detail.modules as m (m.id)}<option value={m.id}>{m.name}</option>{/each}
        </NativeSelect>
      {/if}
      {#if canEdit && !adding}<Button class="ml-auto" onclick={() => (adding = true)}>{t('Tugas baru')}</Button>{/if}
    </div>
    {#if adding}
      <form onsubmit={add} class="flex flex-wrap items-center gap-2 border-y border-border bg-card px-4 py-3 md:px-6">
        <Input class="min-w-0 flex-1 basis-48" aria-label={t('Judul tugas baru')} placeholder={t('Tulis judul, lalu tekan Enter')} maxlength={250} required {@attach focus} onkeydown={(e) => e.key === 'Escape' && (adding = false)} bind:value={title} />
        <NativeSelect class="w-auto" aria-label={t('Status tugas baru')} bind:value={stateID}>
          <option value="">{t('Status awal')}</option>
          {#each data.detail.states as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
        </NativeSelect>
        <Button type="submit" disabled={busy}>{t('Tambah')}</Button>
        <Button variant="outline" onclick={() => (adding = false)}>{t('Selesai')}</Button>
      </form>
    {/if}
    {#if !data.issues.size}
      <p class="hint p-6 text-center">{t('Belum ada tugas.')} {canEdit ? t('Tekan "Tugas baru" untuk membuat yang pertama.') : ''}</p>
    {:else if !filtered.length}
      <p class="hint p-6 text-center">{t('Tidak ada tugas yang cocok dengan pencarian atau saringan.')}</p>
    {:else if last === 'board'}
      {#await import('../project/BoardView.svelte') then m}<m.default {data} issues={filtered} {base} {canEdit} />{/await}
    {:else if last === 'table'}
      {#await import('../project/TableView.svelte') then m}<m.default {data} issues={filtered} {base} {canEdit} />{/await}
    {:else}
      <ListView {data} issues={filtered} {base} {canEdit} />
    {/if}
    {#if number}
      {#await import('../project/IssueDialog.svelte') then m}
        {#key number}<m.default {data} {number} {base} {canEdit} close={() => go(`${base}/${last}`)} />{/key}
      {/await}
    {/if}
  {/if}
</main>
