<script lang="ts">
  import type { Snippet } from 'svelte'
  import { lang, langNames, setLang, t } from './i18n.svelte'
  let { title, children }: { title: string; children: Snippet } = $props()
  const other = $derived(lang.value === 'id' ? 'en' : 'id')
</script>

<main class="flex flex-1 flex-col md:flex-row">
  <!-- Logo diperbesar menjadi satu-satunya gambar di halaman masuk. -->
  <div class="shell flex shrink-0 flex-col justify-between gap-8 p-6 md:w-1/2 md:p-12">
    <div class="flex items-center justify-between gap-4">
      <p class="font-display text-xl font-bold tracking-tight md:text-2xl">Sprintline</p>
      <!-- Sebelum masuk, halaman pengaturan belum dapat dibuka. -->
      <button lang={other} class="-mr-3 min-h-11 rounded-lg px-3 text-sm font-medium text-white/85 hover:bg-white/15 hover:text-white" title={t('Ganti bahasa')} onclick={() => setLang(other)}>{langNames[other]}</button>
    </div>
    <div class="space-y-3 md:space-y-8" aria-hidden="true">
      <div class="h-4 w-7/12 rounded-full bg-white md:h-14"></div>
      <div class="h-4 w-full rounded-full bg-[#d9502f] md:h-14"></div>
      <div class="h-4 w-5/12 rounded-full bg-white md:h-14"></div>
    </div>
    <span class="hidden md:block"></span>
  </div>
  <div class="flex flex-1 flex-col px-6 py-10 md:justify-center md:px-12">
    <div class="w-full max-w-sm">
      <h1>{title}</h1>
      <div class="mt-6">{@render children()}</div>
    </div>
  </div>
</main>
