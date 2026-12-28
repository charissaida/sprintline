<script lang="ts">
  import { cn, type WithElementRef, type WithoutChildren } from '$lib/utils.js'
  import type { HTMLTextareaAttributes } from 'svelte/elements'

  let { ref = $bindable(null), value = $bindable(), class: className, ...restProps }: WithoutChildren<WithElementRef<HTMLTextareaAttributes, HTMLTextAreaElement>> = $props()
</script>

<textarea
  bind:this={ref}
  data-slot="textarea"
  class={cn(
    'field-sizing-content min-h-20 w-full rounded-lg border border-input bg-card px-3 py-2.5 text-base font-normal outline-none placeholder:text-muted-foreground enabled:hover:border-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 aria-invalid:border-destructive disabled:cursor-not-allowed disabled:opacity-60 md:text-sm',
    className,
  )}
  bind:value
  {...restProps}></textarea>
