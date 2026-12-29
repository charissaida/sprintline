<script lang="ts">
  import { buttonVariants } from '$lib/components/ui/button'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import { cn } from '$lib/utils'
  import { Checkbox } from '$lib/components/ui/checkbox'
  import { chosen, fieldNames, fields, type Field, type Filters, type Options } from '../lib/filter'
  import { t } from '../lib/i18n.svelte'

  let { options, filters = $bindable() }: { options: Options; filters: Filters } = $props()
  const id = $props.id()
  let button: HTMLButtonElement
  let popup: HTMLDivElement
  let open = $state(false)
  const counts = $derived(Object.fromEntries(fields.map((f) => [f, chosen(options, filters, f).length])) as Record<Field, number>)
  const total = $derived(fields.filter((f) => counts[f]).length)

  // Popover bawaan peramban sudah mengurus Escape, klik di luar, dan fokus kembali ke tombol.
  function place(e: ToggleEvent) {
    open = e.newState === 'open'
    if (!open) return
    const r = button.getBoundingClientRect()
    popup.style.left = Math.max(16, Math.min(r.left, innerWidth - 336)) + 'px'
    popup.style.top = r.bottom + 4 + 'px'
    popup.style.maxHeight = innerHeight - r.bottom - 16 + 'px'
  }
  function toggle(f: Field, value: string) {
    const list = filters[f] ?? []
    filters = { ...filters, [f]: list.includes(value) ? list.filter((v) => v !== value) : [...list, value] }
  }
</script>

<svelte:window onresize={() => popup.hidePopover()} />

<button bind:this={button} type="button" popovertarget={id} class={cn(buttonVariants({ variant: 'outline' }))}>
  {t('Saring')}{#if total}<span class="min-w-5 rounded-full bg-primary px-1.5 text-center text-xs leading-5 text-primary-foreground tabular-nums"><span class="sr-only">, {t('aktif')}: </span>{total}</span>{/if}
</button>

<div bind:this={popup} {id} popover="auto" role="group" aria-label={t('Saring tugas')} onbeforetoggle={place} class="fixed inset-auto m-0 w-80 max-w-[calc(100vw-2rem)] overflow-y-auto rounded-lg border border-border bg-popover p-1 text-popover-foreground shadow-md">
  {#each open ? fields : [] as f (f)}
    {#if options[f].length}
      <details name={id} class="group">
        <summary class="flex min-h-11 items-center gap-2 rounded-md px-3 text-sm font-medium hover:bg-muted">
          {t(fieldNames[f])}<span class="ml-auto font-normal text-muted-foreground tabular-nums">{counts[f] || t('Semua')}</span><ChevronDown class="size-4 text-muted-foreground group-open:rotate-180" aria-hidden="true" />
        </summary>
        <div class="pb-2 pl-3">
          {#each options[f] as o (o.id)}
            <label class="flex min-h-11 items-center gap-3 rounded-md px-3 text-sm hover:bg-muted">
              <Checkbox bind:checked={() => !!filters[f]?.includes(o.id), () => toggle(f, o.id)} /><span class="min-w-0 break-words">{o.name}</span>
            </label>
          {/each}
        </div>
      </details>
    {/if}
  {/each}
</div>
