<script lang="ts" generics="T">
  import type { Snippet } from 'svelte'
  // Hanya baris yang terlihat yang dirender, sehingga ribuan tugas tetap ringan.
  let { items, size, key, row, header, wide = '' }: { items: T[]; size: number; key: (t: T) => string; row: Snippet<[T]>; header?: Snippet; wide?: string } = $props()
  let top = $state(0)
  let height = $state(600)
  const first = $derived(Math.max(0, Math.floor(top / size) - 8))
  const shown = $derived(items.slice(first, Math.ceil((top + height) / size) + 8))
</script>

<div class="min-h-0 flex-1 overflow-auto" bind:clientHeight={height} onscroll={(e) => (top = e.currentTarget.scrollTop)}>
  {@render header?.()}
  <div role="list" class={['relative', wide]} style:height={items.length * size + 'px'}>
    {#each shown as item, i (key(item))}
      <div role="listitem" aria-setsize={items.length} aria-posinset={first + i + 1} class="absolute inset-x-0" style:top={(first + i) * size + 'px'} style:height={size + 'px'}>
        {@render row(item)}
      </div>
    {/each}
  </div>
</div>
