<script lang="ts">
  import { cn, type WithElementRef } from '$lib/utils.js'
  import type { HTMLInputAttributes } from 'svelte/elements'

  // Memakai kotak centang peramban, bukan Bits UI, agar halaman awal tetap ringan.
  let { ref = $bindable(null), checked = $bindable(false), class: className, ...restProps }: WithElementRef<Omit<HTMLInputAttributes, 'type'>, HTMLInputElement> = $props()
</script>

<input bind:this={ref} bind:checked data-slot="checkbox" type="checkbox" class={cn('size-4 shrink-0 accent-primary disabled:opacity-60', className)} {...restProps} />
