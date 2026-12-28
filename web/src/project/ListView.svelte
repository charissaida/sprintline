<script lang="ts">
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { priorityNames, type Issue, type Priority, type State } from '../lib/api'
  import { byOrder, type ProjectData } from '../lib/project.svelte'
  import Meta from './Meta.svelte'
  import PriorityMark from './PriorityMark.svelte'
  import StateBar from './StateBar.svelte'
  import StateSelect from './StateSelect.svelte'
  import Virtual from './Virtual.svelte'
  import { t } from '../lib/i18n.svelte'

  let { data, issues, base, canEdit }: { data: ProjectData; issues: Issue[]; base: string; canEdit: boolean } = $props()
  type By = 'state' | 'priority' | 'assignee' | 'cycle' | 'module'
  let by = $state<By>((localStorage.getItem('group-by') as By) || 'state')
  type Row = { kind: 'group'; id: string; name: string; count: number; state?: State } | { kind: 'issue'; id: string; issue: Issue }

  const rows = $derived.by(() => {
    const groups: { id: string; name: string }[] =
      by === 'state'
        ? data.detail!.states
        : by === 'priority'
          ? (Object.keys(priorityNames) as Priority[]).map((id) => ({ id, name: t(priorityNames[id]) }))
          : by === 'cycle'
            ? [...data.detail!.cycles, { id: '', name: t('Tanpa sprint') }]
            : by === 'module'
              ? [...data.detail!.modules, { id: '', name: t('Tanpa modul') }]
              : [...data.detail!.people.map((p) => ({ id: p.user_id, name: p.name })), { id: '', name: t('Belum ditugaskan') }]
    const known = new Set(groups.map((g) => g.id))
    const held = new Map<string, Issue[]>()
    for (const i of issues) {
      const all = by === 'state' ? [i.state_id] : by === 'priority' ? [i.priority] : by === 'cycle' ? [i.cycle_id ?? ''] : by === 'module' ? [i.module_id ?? ''] : i.assignees
      const keys = all.filter((k) => known.has(k))
      if (!keys.length) keys.push('')
      for (const k of keys) held.get(k)?.push(i) ?? held.set(k, [i])
    }
    const out: Row[] = []
    for (const g of groups) {
      const list = held.get(g.id)
      if (!list) continue
      out.push({ kind: 'group', id: 'g' + g.id, name: g.name, count: list.length, state: data.detail!.states.find((s) => s.id === g.id) })
      for (const issue of list.sort(byOrder)) out.push({ kind: 'issue', id: g.id + issue.id, issue })
    }
    return out
  })
</script>

{#snippet line(i: Issue)}
  <div class="flex h-full items-center gap-2 border-b border-border px-4 hover:bg-card md:px-6">
    <PriorityMark value={i.priority} />
    <a class="flex h-full min-w-0 flex-1 items-center gap-2" href={`${base}/${i.number}`}>
      <span class="hidden w-16 shrink-0 text-xs text-muted-foreground tabular-nums sm:block">{data.detail!.project.identifier}-{i.number}</span>
      <span class="truncate">{i.title}</span>
    </a>
    <Meta {data} issue={i} />
    <span class="w-30 shrink-0 sm:w-36"><StateSelect {data} issue={i} disabled={!canEdit} /></span>
  </div>
{/snippet}

<label class="hint flex items-center gap-1 px-4 whitespace-nowrap md:px-6">
  {t('Kelompokkan menurut')}
  <NativeSelect variant="ghost" class="w-auto" bind:value={by} onchange={() => localStorage.setItem('group-by', by)}>
    <option value="state">Status</option>
    <option value="priority">{t('Prioritas')}</option>
    <option value="assignee">{t('Penanggung jawab')}</option>
    <option value="cycle">Sprint</option>
    <option value="module">{t('Modul')}</option>
  </NativeSelect>
</label>

<Virtual items={rows} size={48} key={(r) => r.id}>
  {#snippet row(r)}
    {#if r.kind === 'group'}
      <div class="mx-4 flex h-full items-end gap-2 border-b-2 border-foreground pb-1.5 font-display font-bold md:mx-6"><span class="truncate">{r.name}</span><span class="text-muted-foreground tabular-nums">{r.count}</span>{#if r.state}<StateBar state={r.state} class="mb-2 ml-auto h-1.5 w-28 sm:w-36" />{/if}</div>
    {:else}
      {@render line(r.issue)}
    {/if}
  {/snippet}
</Virtual>
