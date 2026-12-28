<script lang="ts">
  import type { Issue } from '../lib/api'
  import type { ProjectData } from '../lib/project.svelte'
  import { t } from '../lib/i18n.svelte'
  let { data, issues }: { data: ProjectData; issues?: Issue[] } = $props()
  const count = $derived.by(() => {
    const groups = new Map(data.detail?.states.map((s) => [s.id, s.group]))
    const n = { done: 0, active: 0, total: 0 }
    for (const i of issues ?? data.issues.values()) {
      const g = groups.get(i.state_id)
      if (!g || g === 'cancelled') continue // yang dibatalkan bukan bagian dari pekerjaan
      n.total++
      if (g === 'completed') n.done++
      else if (g === 'started') n.active++
    }
    return n
  })
</script>

{#if count.total}
  <div class="w-full sm:w-72">
    <p class="hint flex justify-between gap-3 tabular-nums"><span><strong class="font-bold text-foreground">{count.done}</strong> {t('dari {0} selesai', count.total)}</span>{#if count.active}<span class="text-mark">{t('{0} berjalan', count.active)}</span>{/if}</p>
    <div class="mt-1.5 flex h-2 gap-0.5 overflow-hidden rounded-full bg-border" aria-hidden="true">
      {#if count.done}<span class="bg-foreground" style:width={(count.done / count.total) * 100 + '%'}></span>{/if}
      {#if count.active}<span class="bg-mark" style:width={(count.active / count.total) * 100 + '%'}></span>{/if}
    </div>
  </div>
{/if}
