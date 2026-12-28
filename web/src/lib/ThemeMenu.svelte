<script lang="ts">
  import { t } from './i18n.svelte'
  import { setTheme, theme, themeNames, type Theme } from './theme.svelte'

  let { mini }: { mini: boolean } = $props()
  const id = $props.id()
  const label = $derived(t('Tema: {0}', t(themeNames[theme.value])))
  let button: HTMLButtonElement
  let popup: HTMLDivElement

  // Popover bawaan peramban sudah mengurus Escape, klik di luar, dan fokus kembali ke tombol.
  function place(e: ToggleEvent) {
    if (e.newState !== 'open') return
    const r = button.getBoundingClientRect()
    popup.style.left = r.left + 'px'
    popup.style.bottom = innerHeight - r.top + 4 + 'px'
    popup.style.width = Math.max(r.width, 176) + 'px'
  }
  function choose(value: Theme) {
    setTheme(value)
    popup.hidePopover()
  }
</script>

<svelte:window onresize={() => popup.hidePopover()} />

<button bind:this={button} popovertarget={id} class={['shell-item', mini && 'justify-center px-0!']} aria-label={label} title={mini ? label : undefined}>
  <svg viewBox="0 0 20 20" class="size-5 shrink-0" fill="currentColor" aria-hidden="true"><path d="M10 2a8 8 0 1 0 0 16 8 8 0 0 0 0-16zm0 2.200v11.600a5.800 5.800 0 0 1 0-11.600z" fill-rule="evenodd" /></svg>
  {#if !mini}{t('Tema')}<span class="ml-auto font-normal text-white/65">{t(themeNames[theme.value])}</span>{/if}
</button>

<div
  bind:this={popup}
  {id}
  popover="auto"
  role="group"
  aria-label={t('Tema')}
  class="fixed inset-auto m-0 rounded-lg border border-white/20 bg-[#2a2a28] p-1 text-white"
  onbeforetoggle={place}
  ontoggle={(e) => e.newState === 'open' && popup.querySelector<HTMLElement>('[aria-pressed=true]')?.focus()}
>
  {#each Object.entries(themeNames) as [value, name] (value)}
    <button class="shell-item aria-pressed:font-bold aria-pressed:text-white" aria-pressed={theme.value === value} onclick={() => choose(value as Theme)}>
      {t(name)}
      {#if theme.value === value}<svg viewBox="0 0 20 20" class="ml-auto size-4" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true"><path d="m4 10.500 4 4 8-9" /></svg>{/if}
    </button>
  {/each}
</div>
