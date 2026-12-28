<script lang="ts">
  import ChevronDownIcon from '@lucide/svelte/icons/chevron-down'
  import { buttonVariants } from '$lib/components/ui/button'
  import * as Command from '$lib/components/ui/command'
  import * as Popover from '$lib/components/ui/popover'
  import { cn } from '$lib/utils'
  import { t } from '../lib/i18n.svelte'

  type Option = { id: string; name: string; color?: string }
  let { label, empty, options, selected, disabled, toggle }: { label: string; empty: string; options: Option[]; selected: string[]; disabled: boolean; toggle: (id: string) => void } = $props()
  const chosen = $derived(options.filter((o) => selected.includes(o.id)))
  const id = $props.id()
</script>

{#snippet dot(o: Option)}{#if o.color}<span class="size-3 shrink-0 rounded-sm" style:background-color={o.color}></span>{/if}{/snippet}

<div class="grid gap-1.5">
  <span class="text-sm font-medium" id={id + 'l'}>{label}</span>
  <Popover.Root>
    <Popover.Trigger {disabled} aria-labelledby={`${id}l ${id}v`} class={cn(buttonVariants({ variant: 'outline' }), 'h-auto min-h-11 w-full justify-between bg-card px-3 py-2 text-left font-normal whitespace-normal')}>
      <span id={id + 'v'} class="flex min-w-0 flex-wrap gap-x-3 gap-y-1">
        {#each chosen as o (o.id)}<span class="flex min-w-0 items-center gap-1.5">{@render dot(o)}{o.name}</span>{:else}<span class="text-muted-foreground">{empty}</span>{/each}
      </span>
      <ChevronDownIcon class="text-muted-foreground" aria-hidden="true" />
    </Popover.Trigger>
    <Popover.Content align="start" class="w-(--bits-popover-anchor-width) min-w-64 p-0" aria-label={label}>
      <!-- Dicari menurut nama, sedangkan nilainya ID karena nama bisa sama. -->
      <Command.Root filter={(_, search, words) => (words?.[0].toLowerCase().includes(search.trim().toLowerCase()) ? 1 : 0)}>
        <Command.Input placeholder={t('Cari nama')} aria-label={t('Cari {0}', label.toLowerCase())} />
        <Command.List>
          <Command.Empty>{t('Tidak ada yang cocok.')}</Command.Empty>
          {#each options as o (o.id)}
            <Command.Item value={o.id} keywords={[o.name]} data-checked={selected.includes(o.id)} onSelect={() => toggle(o.id)}>
              {@render dot(o)}<span class="min-w-0 break-words">{o.name}</span>{#if selected.includes(o.id)}<span class="sr-only">{t('(terpilih)')}</span>{/if}
            </Command.Item>
          {/each}
        </Command.List>
      </Command.Root>
    </Popover.Content>
  </Popover.Root>
</div>
