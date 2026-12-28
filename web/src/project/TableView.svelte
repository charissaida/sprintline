<script lang="ts">
  import { Input } from '$lib/components/ui/input'
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { priorityNames, type Issue, type IssueDetail, type Priority } from '../lib/api'
  import { setField, type ProjectData } from '../lib/project.svelte'
  import GroupSelect from './GroupSelect.svelte'
  import StateSelect from './StateSelect.svelte'
  import Virtual from './Virtual.svelte'
  import { t, type Key } from '../lib/i18n.svelte'

  let { data, issues, base, canEdit }: { data: ProjectData; issues: Issue[]; base: string; canEdit: boolean } = $props()
  type Col = 'number' | 'title' | 'state' | 'priority' | 'start_date' | 'due_date' | 'estimate' | 'cycle' | 'module'
  const hasCycle = $derived(data.detail!.cycles.length > 0)
  const hasModule = $derived(data.detail!.modules.length > 0)
  const cols = $derived<[Col, Key][]>( [['number', 'Kode'], ['title', 'Judul'], ['state', 'Status'], ['priority', 'Prioritas'], ['start_date', 'Mulai'], ['due_date', 'Tenggat'], ['estimate', 'Poin'], ...(hasCycle ? [['cycle', 'Sprint'] as [Col, Key]] : []), ...(hasModule ? [['module', 'Modul'] as [Col, Key]] : [])])
  const grid = 'grid items-center gap-2 px-4 md:px-6'
  const columns = $derived('6rem minmax(16rem,1fr) 10rem 10rem 9rem 9rem 5rem' + ' 10rem'.repeat(cols.length - 7))
  const wide = $derived(['min-w-[71rem]', 'min-w-[82rem]', 'min-w-[92rem]'][cols.length - 7])
  let sort = $state<Col>('number')
  let down = $state(true)

  const sorted = $derived.by(() => {
    const states = new Map(data.detail!.states.map((s, i) => [s.id, i]))
    const ranks = new Map(Object.keys(priorityNames).map((p, i) => [p, i]))
    const place = (list: { id: string }[], id: string | null) => (id === null ? null : list.findIndex((x) => x.id === id))
    const value = (i: Issue) =>
      sort === 'cycle' ? place(data.detail!.cycles, i.cycle_id) : sort === 'module' ? place(data.detail!.modules, i.module_id) : sort === 'state' ? states.get(i.state_id)! : sort === 'priority' ? ranks.get(i.priority)! : sort === 'title' ? i.title.toLowerCase() : i[sort]
    return [...issues].sort((a, b) => {
      const x = value(a)
      const y = value(b)
      if (x === y) return b.number - a.number
      if (x === null) return 1 // kolom kosong selalu di bawah
      if (y === null) return -1
      return (x < y ? -1 : 1) * (down ? -1 : 1)
    })
  })

  /** Isian dikembalikan ke nilai tampilan jika tidak valid atau ditolak server. */
  async function save(el: HTMLInputElement, i: Issue, changes: Partial<IssueDetail>, field: 'title' | 'start_date' | 'due_date' | 'estimate') {
    const ok = el.checkValidity() && (await data.edit(i.id, changes))
    if (!ok) setField(el, String(data.issues.get(i.id)?.[field] ?? ''))
  }
</script>

<Virtual items={sorted} size={44} key={(i) => i.id} {wide}>
  {#snippet header()}
    <div class={[grid, 'sticky top-0 z-10 h-12 border-b-2 border-foreground bg-background', wide]} style:grid-template-columns={columns}>
      {#each cols as [id, name] (id)}
        <button class="h-full text-left text-sm font-bold hover:underline" aria-label={t('Urutkan menurut {0}', t(name))} onclick={() => (sort === id ? (down = !down) : ((sort = id), (down = false)))}>
          {t(name)}{sort === id ? (down ? ' ↓' : ' ↑') : ''}
        </button>
      {/each}
    </div>
  {/snippet}
  {#snippet row(i)}
    <div class={[grid, 'h-full border-b border-border hover:bg-card']} style:grid-template-columns={columns}>
      <a class="link text-sm tabular-nums" href={`${base}/${i.number}`}>{data.detail!.project.identifier}-{i.number}</a>
      <Input variant="ghost" class="cursor-text!" aria-label={t('Judul {0}', i.number)} maxlength={250} required disabled={!canEdit} value={i.title} onchange={(e) => save(e.currentTarget, i, { title: e.currentTarget.value }, 'title')} />
      <StateSelect {data} issue={i} disabled={!canEdit} />
      <NativeSelect variant="ghost" aria-label={t('Prioritas {0}', i.number)} disabled={!canEdit} value={i.priority} onValueChange={(v) => data.edit(i.id, { priority: v as Priority })}>
        {#each Object.entries(priorityNames) as [id, name] (id)}<option value={id}>{t(name)}</option>{/each}
      </NativeSelect>
      <Input variant="ghost" type="date" aria-label={t('Mulai {0}', i.number)} disabled={!canEdit} value={i.start_date ?? ''} onchange={(e) => save(e.currentTarget, i, { start_date: e.currentTarget.value || null }, 'start_date')} />
      <Input variant="ghost" type="date" aria-label={t('Tenggat {0}', i.number)} disabled={!canEdit} value={i.due_date ?? ''} onchange={(e) => save(e.currentTarget, i, { due_date: e.currentTarget.value || null }, 'due_date')} />
      <Input variant="ghost" type="number" min="0" max="999" step="1" aria-label={t('Poin {0}', i.number)} disabled={!canEdit} value={i.estimate ?? ''} onchange={(e) => save(e.currentTarget, i, { estimate: e.currentTarget.value === '' ? null : +e.currentTarget.value }, 'estimate')} />
      {#if hasCycle}<GroupSelect {data} issue={i} field="cycle_id" variant="ghost" aria-label={`Sprint ${i.number}`} disabled={!canEdit} />{/if}
      {#if hasModule}<GroupSelect {data} issue={i} field="module_id" variant="ghost" aria-label={t('Modul {0}', i.number)} disabled={!canEdit} />{/if}
    </div>
  {/snippet}
</Virtual>
