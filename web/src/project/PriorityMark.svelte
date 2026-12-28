<script lang="ts">
  import { priorityNames, type Priority } from '../lib/api'
  import { t } from '../lib/i18n.svelte'
  let { value }: { value: Priority } = $props()
  const bars = $derived({ urgent: 3, high: 3, medium: 2, low: 1, none: 0 }[value])
</script>

<svg viewBox="0 0 16 16" class={['size-4 shrink-0', value === 'urgent' ? 'text-destructive' : 'text-muted-foreground']} role="img" aria-label={t(priorityNames[value])}>
  <title>{t(priorityNames[value])}</title>
  {#each [0, 1, 2] as i (i)}
    <rect x={2 + i * 4.5} y={10 - i * 3.5} width="3" height={4 + i * 3.5} rx="1" fill="currentColor" opacity={i < bars ? 1 : 0.25} />
  {/each}
</svg>
