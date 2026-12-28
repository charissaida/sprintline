<script lang="ts">
  import ChevronDownIcon from '@lucide/svelte/icons/chevron-down'
  import { cn, type WithElementRef } from '$lib/utils.js'
  import type { HTMLSelectAttributes } from 'svelte/elements'

  type Props = WithElementRef<Omit<HTMLSelectAttributes, 'size'>, HTMLSelectElement> & {
    variant?: 'default' | 'ghost'
    /** Jika diisi, pilihan baru berubah setelah `value` dari luar berubah, sehingga batal sendiri saat ditolak server. */
    onValueChange?: (value: string) => unknown
  }
  let { ref = $bindable(null), value = $bindable(), variant = 'default', class: className, onValueChange, onchange, children, ...restProps }: Props = $props()
</script>

<div class={cn('relative w-full min-w-0 font-normal has-[select:disabled]:opacity-60', variant === 'ghost' && 'has-[select:disabled]:opacity-100', className)} data-slot="native-select-wrapper">
  <select
    bind:this={ref}
    {value}
    data-slot="native-select"
    class={cn(
      'h-11 w-full min-w-0 appearance-none items-center truncate rounded-lg border pr-8 pl-3 text-base text-foreground outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:cursor-not-allowed md:text-sm',
      variant === 'ghost' ? 'border-transparent bg-transparent pr-5 pl-1 text-sm enabled:hover:border-input' : 'border-input bg-card enabled:hover:border-foreground',
    )}
    onchange={(e) => {
      const el = e.currentTarget
      const next = el.value
      if (onValueChange) {
        el.value = value
        onValueChange(next)
      } else value = next
      onchange?.(e)
    }}
    onkeydowncapture={(e) => {
      // Escape cukup menutup daftarnya, tidak ikut menutup panel di belakangnya.
      if (e.key === 'Escape' && CSS.supports('selector(:open)') && e.currentTarget.matches(':open')) e.stopPropagation()
    }}
    {...restProps}
  >
    {@render children?.()}
  </select>
  {#if !(variant === 'ghost' && restProps.disabled)}<ChevronDownIcon class={cn('pointer-events-none absolute top-1/2 right-2.5 size-4 -translate-y-1/2 text-muted-foreground', variant === 'ghost' && 'right-0.5')} aria-hidden="true" />{/if}
</div>
