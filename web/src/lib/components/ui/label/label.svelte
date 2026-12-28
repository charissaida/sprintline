<script lang="ts">
  import { cn, type WithElementRef } from '$lib/utils.js'
  import type { HTMLLabelAttributes } from 'svelte/elements'

  // Memakai <label> biasa, bukan Bits UI, agar halaman awal tetap ringan. Isian diletakkan di dalamnya.
  let { ref = $bindable(null), class: className, children, ...restProps }: WithElementRef<HTMLLabelAttributes, HTMLLabelElement> = $props()
</script>

<label bind:this={ref} data-slot="label" class={cn('grid gap-1.5 text-sm font-medium', className)} {...restProps}>
  {@render children?.()}
</label>
