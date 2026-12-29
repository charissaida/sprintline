<script lang="ts">
  import type { Issue, State } from '../lib/api'
  import { grouped, type GroupBy } from '../lib/filter'
  import { byOrder, type ProjectData } from '../lib/project.svelte'
  import GroupPicker from './GroupPicker.svelte'
  import Meta from './Meta.svelte'
  import PriorityMark from './PriorityMark.svelte'
  import StateBar from './StateBar.svelte'
  import StateSelect from './StateSelect.svelte'
  import Virtual from './Virtual.svelte'

  let { data, issues, base, canEdit, by = $bindable() }: { data: ProjectData; issues: Issue[]; base: string; canEdit: boolean; by: GroupBy } = $props()
  type Row = { kind: 'group'; id: string; name: string; count: number; state?: State } | { kind: 'issue'; id: string; issue: Issue }

  const rows = $derived(
    grouped(data, issues, by).flatMap(({ id, name, list }): Row[] => [
      { kind: 'group', id: 'g' + id, name, count: list.length, state: data.detail!.states.find((s) => s.id === id) },
      ...list.sort(byOrder).map((issue): Row => ({ kind: 'issue', id: id + issue.id, issue })),
    ]),
  )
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

<div class="px-4 md:px-6"><GroupPicker bind:by /></div>

<Virtual items={rows} size={48} key={(r) => r.id}>
  {#snippet row(r)}
    {#if r.kind === 'group'}
      <div class="mx-4 flex h-full items-end gap-2 border-b-2 border-foreground pb-1.5 font-display font-bold md:mx-6"><span class="truncate">{r.name}</span><span class="text-muted-foreground tabular-nums">{r.count}</span>{#if r.state}<StateBar state={r.state} class="mb-2 ml-auto h-1.5 w-28 sm:w-36" />{/if}</div>
    {:else}
      {@render line(r.issue)}
    {/if}
  {/snippet}
</Virtual>
