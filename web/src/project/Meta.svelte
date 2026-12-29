<script lang="ts">
  import type { Issue } from '../lib/api'
  import { initials, isLate, showDate, type ProjectData } from '../lib/project.svelte'
  import { t } from '../lib/i18n.svelte'
  let { data, issue }: { data: ProjectData; issue: Issue } = $props()
  const people = $derived((data.detail?.people ?? []).filter((p) => issue.assignees.includes(p.user_id)))
  const late = $derived(isLate(data, issue))
</script>

{#if issue.due_date}
  <span class={['shrink-0 text-xs', late ? 'font-semibold text-destructive' : 'text-muted-foreground']}>{late ? t('Lewat') + ' ' : ''}{showDate(issue.due_date)}</span>
{/if}
{#if people.length}
  <span class="flex shrink-0 -space-x-1.5">
    {#each people.slice(0, 3) as p (p.user_id)}
      <span class="grid size-6 place-items-center rounded-full border border-card bg-primary text-[10px] font-semibold text-primary-foreground" title={p.name} role="img" aria-label={p.name}>{initials(p.name)}</span>
    {/each}
    {#if people.length > 3}<span class="pl-2.5 text-xs leading-6 text-muted-foreground">+{people.length - 3}</span>{/if}
  </span>
{/if}
