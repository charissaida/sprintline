<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { dndzone, TRIGGERS, type DndEvent } from 'svelte-dnd-action'
  import { fromAction } from 'svelte/attachments'
  import type { Issue } from '../lib/api'
  import { byOrder, type ProjectData } from '../lib/project.svelte'
  import Meta from './Meta.svelte'
  import PriorityMark from './PriorityMark.svelte'
  import StateBar from './StateBar.svelte'
  import StateSelect from './StateSelect.svelte'
  import { t } from '../lib/i18n.svelte'

  let { data, issues, base, canEdit }: { data: ProjectData; issues: Issue[]; base: string; canEdit: boolean } = $props()
  const PAGE = 40
  let limits = $state<Record<string, number>>({})
  let dragging = $state(false)

  const all = $derived.by(() => {
    const out: Record<string, Issue[]> = Object.fromEntries(data.detail!.states.map((s) => [s.id, []]))
    for (const i of issues) out[i.state_id]?.push(i)
    for (const k in out) out[k].sort(byOrder)
    return out
  })
  let shown = $state.raw<Record<string, Issue[]>>({})
  // Selama kartu digeser, perubahan dari orang lain ditahan agar papan tidak bergerak di bawah jari.
  $effect.pre(() => {
    if (!dragging) shown = Object.fromEntries(Object.entries(all).map(([k, v]) => [k, v.slice(0, limits[k] ?? PAGE)]))
  })

  function consider(state: string, e: CustomEvent<DndEvent<Issue>>) {
    dragging = true
    shown = { ...shown, [state]: e.detail.items }
  }

  function finalize(state: string, e: CustomEvent<DndEvent<Issue>>) {
    const { items, info } = e.detail
    shown = { ...shown, [state]: items }
    if (info.trigger === TRIGGERS.DROPPED_INTO_ZONE) {
      const at = items.findIndex((i) => i.id === info.id)
      const rest = all[state].filter((i) => i.id !== info.id)
      // Di bawah kartu terakhir yang tampil masih mungkin ada kartu yang belum ditampilkan.
      const before = items[at + 1] ?? rest[items.length - 1]
      const cur = data.issues.get(info.id)
      const same = cur?.state_id === state && all[state].findIndex((i) => i.id === info.id) === at
      if (cur && !same) data.move(info.id, state, before && data.issues.get(before.id))
    }
    if (info.trigger !== TRIGGERS.DROPPED_INTO_ANOTHER) dragging = false
  }

  // Kejadian milik svelte-dnd-action, tidak dikenal oleh tipe HTML bawaan.
  const dropEvents = (state: string): object => ({
    onconsider: (e: CustomEvent<DndEvent<Issue>>) => consider(state, e),
    onfinalize: (e: CustomEvent<DndEvent<Issue>>) => finalize(state, e),
  })
</script>

<div class="flex min-h-0 flex-1 snap-x gap-5 overflow-x-auto px-4 pt-1 pb-4 sm:snap-none md:px-6">
  {#each data.detail!.states as s (s.id)}
    <section class="flex w-72 shrink-0 snap-center flex-col" aria-label={s.name}>
      <h2 class="flex items-baseline justify-between gap-2 pb-2">
        <span class="truncate">{s.name}</span><span class="text-muted-foreground tabular-nums">{all[s.id].length}</span>
      </h2>
      <StateBar state={s} class="h-1.5 w-full" />
      <div class="mt-3 min-h-0 flex-1 overflow-y-auto pb-2">
        <div
          class="min-h-24 space-y-2 rounded-lg outline-none"
          {@attach fromAction(dndzone, () => ({ items: shown[s.id] ?? [], flipDurationMs: 0, dragDisabled: !canEdit, dropTargetStyle: {}, dropTargetClasses: ['bg-border'], delayTouchStart: 200, autoAriaDisabled: true, zoneTabIndex: -1, zoneItemTabIndex: -1 }))}
          {...dropEvents(s.id)}
        >
          {#each shown[s.id] ?? [] as i (i.id)}
            <article class="rounded-lg bg-card px-3 pt-3 pb-1">
              <a class="block font-medium break-words hover:underline" draggable="false" href={`${base}/${i.number}`}>
                <span class="block text-xs font-normal text-muted-foreground tabular-nums">{data.detail!.project.identifier}-{i.number}</span>{i.title}
              </a>
              <div class="mt-1 flex items-center gap-2">
                <PriorityMark value={i.priority} />
                <span class="mr-auto min-w-0"><StateSelect {data} issue={i} disabled={!canEdit} /></span>
                <Meta {data} issue={i} />
              </div>
            </article>
          {/each}
        </div>
        {#if all[s.id].length > (limits[s.id] ?? PAGE)}
          <Button variant="outline" class="mt-2 w-full text-sm" onclick={() => (limits[s.id] = (limits[s.id] ?? PAGE) + PAGE)}>{t('Tampilkan lagi ({0})', all[s.id].length - (limits[s.id] ?? PAGE))}</Button>
        {/if}
      </div>
    </section>
  {/each}
</div>
