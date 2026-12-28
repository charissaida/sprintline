<script lang="ts">
  import { cn, type WithElementRef } from '$lib/utils.js'
  import type { HTMLInputAttributes } from 'svelte/elements'

  // ghost: isian di dalam baris, garisnya baru terlihat saat disentuh.
  type Props = WithElementRef<HTMLInputAttributes> & { variant?: 'default' | 'ghost' }
  let { ref = $bindable(null), value = $bindable(), type, variant = 'default', class: className, 'data-slot': dataSlot = 'input', ...restProps }: Props = $props()
</script>

<!-- 16px di HP mencegah iOS memperbesar layar saat isian disentuh. -->
<input
  bind:this={ref}
  data-slot={dataSlot}
  class={cn(
    'h-11 w-full min-w-0 rounded-lg border px-3 text-base font-normal outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 aria-invalid:border-destructive disabled:cursor-not-allowed md:text-sm',
    variant === 'ghost' ? 'truncate border-transparent bg-transparent px-1.5 enabled:hover:border-input' : 'border-input bg-card enabled:hover:border-foreground disabled:opacity-60',
    className,
  )}
  {type}
  bind:value
  {...restProps}
/>
