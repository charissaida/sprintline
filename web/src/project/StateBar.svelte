<script lang="ts">
  import type { State } from '../lib/api'
  // Panjang isi menunjukkan tahap, sehingga status tidak dibedakan oleh warna saja.
  let { state, class: size = 'h-1.5 w-5' }: { state: State | undefined; class?: string } = $props()
  const fill = { backlog: 12, unstarted: 33, started: 66, completed: 100, cancelled: 0 }
</script>

{#if state}
  <span class={['block shrink-0 overflow-hidden rounded-full', size]} style:background-color={`color-mix(in srgb, ${state.color} 35%, transparent)`}>
    <span class="block h-full rounded-full" style:width={fill[state.group] + '%'} style:background-color={state.color}></span>
  </span>
{/if}
