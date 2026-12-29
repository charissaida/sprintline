<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { onDestroy, untrack } from 'svelte'
  import { message, type Issue, type Layout, type Priority, type Project, type Workspace } from '../lib/api'
  import { chosen, filterOptions, matcher, sameView, type Field, type Filters, type GroupBy, type SortBy } from '../lib/filter'
  import { notify } from '../lib/notify'
  import { ProjectData } from '../lib/project.svelte'
  import { go, session } from '../lib/state.svelte'
  import Filter from '../project/Filters.svelte'
  import ListView from '../project/ListView.svelte'
  import Views from '../project/Views.svelte'
  import Progress from '../project/Progress.svelte'
  import { t, type Key } from '../lib/i18n.svelte'

  // sub adalah tampilan, nomor tugas, atau bagian proyek. item adalah ID di dalam bagian itu.
  let { project, workspace, sub, item }: { project: Project; workspace: Workspace; sub: string; item: string } = $props()
  // svelte-ignore state_referenced_locally
  const data = new ProjectData(project.id)
  onDestroy(() => data.close())
  $effect(() => {
    if (!data.error) return
    notify(data.error, 'error')
    data.error = ''
  })

  const views: Record<Layout, Key> = { list: 'Daftar', board: 'Papan', table: 'Tabel', calendar: 'Kalender', gantt: 'Gantt' }
  const base = $derived(`/w/${workspace.slug}/${project.identifier}`)
  // Tampilan terakhir diingat, dan tetap terlihat di belakang detail tugas.
  let last = $state<Layout>((localStorage.getItem('view') as Layout) || 'list')
  $effect.pre(() => {
    if (sub in views) localStorage.setItem('view', (last = sub as Layout))
  })
  const pages: Record<string, Key> = { summary: 'Ringkasan', sprints: 'Sprint', modules: 'Modul', pages: 'Halaman' }
  const page = $derived(sub === 'settings' || sub === 'import' || sub in pages ? sub : '')
  const number = $derived(/^\d+$/.test(sub) ? Number(sub) : 0)
  const canEdit = $derived((data.detail?.project.role ?? 'guest') !== 'guest')

  let filters = $state.raw<Filters>({})
  let by = $state<GroupBy>((localStorage.getItem('group-by') as GroupBy) || 'state')
  let sort = $state<SortBy>('number')
  let down = $state(true)
  const options = $derived(data.detail && filterOptions(data))
  const filtered = $derived(options ? [...data.issues.values()].filter(matcher(data, options, filters)) : [])

  function show(only: Filters) {
    filters = only
    viewID = ''
    go(`${base}/${sub in pages ? 'list' : last}`)
  }

  // Tampilan tersimpan yang sedang dibuka. Saringannya boleh diubah tanpa langsung menyimpannya.
  let viewID = $state('')
  const view = $derived(data.detail?.views.find((v) => v.id === viewID))
  const settings = $derived({ ...filters, group: by, sort, down })
  const changed = $derived(!!view && (view.layout !== last || !sameView(view.filters, settings)))
  const home = $derived(view && !changed ? `${base}/views/${view.id}` : `${base}/${last}`)
  function openView(id?: string) {
    viewID = '' // dibaca ulang juga jika sedang terbuka
    if (id) go(`${base}/views/${id}`)
  }
  $effect.pre(() => {
    if (sub !== 'views' || !data.loaded || !data.detail || item === viewID) return
    const v = data.detail.views.find((x) => x.id === item)
    untrack(() => {
      if (!v) {
        notify(t('Tampilan ini sudah dihapus atau tidak dibagikan kepada Anda.'), 'error')
        return go(`${base}/${last}`, true)
      }
      const { group, sort: s, down: d, ...rest } = v.filters
      filters = rest
      by = group ?? 'state'
      sort = s ?? 'number'
      down = !!d
      last = v.layout
      viewID = item
    })
  })

  /** Tugas baru mengikuti saringan yang hanya berisi satu pilihan, agar langsung terlihat. */
  function preset(): Partial<Issue> {
    const only = (f: Field) => {
      const list = chosen(options!, filters, f)
      return list.length === 1 && !['none', 'active'].includes(list[0].id) ? list[0].id : undefined
    }
    const person = only('assignee')
    const out: Partial<Issue> = { state_id: only('state'), priority: only('priority') as Priority, cycle_id: only('cycle'), module_id: only('module') }
    if (person) out.assignees = [person === 'me' ? session.user!.id : person]
    if (only('label')) out.labels = [only('label')!]
    return out // yang kosong tidak ikut terkirim
  }

  let adding = $state(false)
  let title = $state('')
  let stateID = $state('')
  let busy = $state(false)
  async function add(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    try {
      await data.create({ title, ...preset(), ...(stateID && { state_id: stateID }) })
      title = ''
    } catch (err) {
      data.error = message(err)
    }
    busy = false
  }
  const focus = (el: HTMLElement) => el.focus()
  // Di HP tab yang sedang dibuka bisa berada di luar layar.
  function showTab(nav: HTMLElement) {
    void [page, last]
    nav.querySelector('[aria-current]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
  }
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
    <nav class="mt-2 -mx-1 flex overflow-x-auto border-b border-border" aria-label={t('Tampilan proyek')} {@attach showTab}>
      {#each Object.entries(views) as [id, name] (id)}
        <a class="tab" href={`${base}/${id}`} aria-current={!page && last === id ? 'page' : undefined}>{t(name)}</a>
      {/each}
      {#each Object.entries(pages) as [id, name] (id)}
        <a class="tab" href={`${base}/${id}`} aria-current={page === id ? 'page' : undefined}>{t(name)}</a>
      {/each}
      <a class="tab ml-auto" href={base + '/settings'} aria-current={page === 'settings' || page === 'import' ? 'page' : undefined}>{t('Pengaturan')}</a>
    </nav>
  </div>

  {#if data.failed}
    <p role="alert" class="p-6">{data.failed} <a class="link" href={'/w/' + workspace.slug}>{t('Lihat proyek lain')}</a></p>
  {:else if !data.loaded || !data.detail}
    <p class="hint p-6" role="status">{t('Memuat…')}</p>
  {:else if page === 'summary'}
    {#await import('../project/Summary.svelte') then m}<m.default {data} {base} {show} />{/await}
  {:else if page === 'sprints'}
    {#await import('../project/Cycles.svelte') then m}<m.default {data} {canEdit} show={(id) => show({ cycle: [id] })} />{/await}
  {:else if page === 'modules'}
    {#await import('../project/Modules.svelte') then m}<m.default {data} {canEdit} show={(id) => show({ module: [id] })} />{/await}
  {:else if page === 'pages'}
    {#await import('../project/Pages.svelte')}<p class="hint p-6" role="status">{t('Memuat…')}</p>{:then m}<m.default {data} id={item} base={base + '/pages'} tasks={base} {canEdit} />{:catch}<p role="alert" class="p-6">{t('Halaman tidak dapat dimuat. Periksa koneksi Anda.')}</p>{/await}
  {:else if page === 'import' && canEdit}
    {#await import('../project/Import.svelte') then m}<m.default {data} {base} />{/await}
  {:else if page}
    {#await import('../project/Settings.svelte') then m}<m.default {data} slug={workspace.slug} />{/await}
  {:else}
    <div class="flex flex-wrap items-center gap-2 px-4 py-3 md:px-6">
      <Input class="min-w-0 flex-1 basis-24 sm:max-w-xs" type="search" maxlength={100} aria-label={t('Cari tugas')} placeholder={t('Cari judul atau kode')} bind:value={() => filters.query ?? '', (query) => (filters = { ...filters, query })} />
      <Filter options={options!} bind:filters />
      {#if canEdit && !adding}<Button class="ml-auto" onclick={() => (adding = true)}>{t('Tugas baru')}</Button>{/if}
    </div>
    <Views {data} {base} options={options!} bind:filters {settings} layout={last} {view} {changed} open={openView} reset={() => show({})} />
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
      <p class="hint p-6 text-center">{t('Belum ada tugas.')} {#if canEdit}{t('Tekan "Tugas baru" untuk membuat yang pertama.')} <a class="link" href={base + '/import'}>{t('Impor dari CSV')}</a>{/if}</p>
    {:else if !filtered.length}
      <p class="hint p-6 text-center">{t('Tidak ada tugas yang cocok dengan pencarian atau saringan.')}</p>
    {:else if last === 'board'}
      {#await import('../project/BoardView.svelte') then m}<m.default {data} issues={filtered} {base} {canEdit} />{/await}
    {:else if last === 'table'}
      {#await import('../project/TableView.svelte') then m}<m.default {data} issues={filtered} {base} {canEdit} bind:sort bind:down />{/await}
    {:else if last === 'calendar'}
      {#await import('../project/CalendarView.svelte') then m}<m.default {data} issues={filtered} {base} {canEdit} />{/await}
    {:else if last === 'gantt'}
      {#await import('../project/GanttView.svelte') then m}<m.default {data} issues={filtered} {base} {canEdit} bind:by />{/await}
    {:else}
      <ListView {data} issues={filtered} {base} {canEdit} bind:by />
    {/if}
    {#if number}
      {#await import('../project/IssueDialog.svelte') then m}
        {#key number}<m.default {data} {number} {base} {canEdit} close={() => go(home)} />{/key}
      {/await}
    {/if}
  {/if}
</main>
