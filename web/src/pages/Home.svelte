<script lang="ts">
  import * as Card from '$lib/components/ui/card'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { api, message, newID, roleNames, type Workspace } from '../lib/api'
  import { go, refresh, session } from '../lib/state.svelte'
  import { t } from '../lib/i18n.svelte'

  let creating = $state(false)
  let id = newID()
  let name = $state('')
  let error = $state('')
  let busy = $state(false)
  const open = $derived(creating || session.workspaces.length === 0)

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      const w = await api<Workspace>('POST', '/workspaces', { id, name })
      await refresh()
      go('/w/' + w.slug)
    } catch (err) {
      error = message(err)
    }
    busy = false
  }
</script>

<main class="w-full max-w-5xl px-4 py-6 md:px-10 md:py-10">
  <div class="flex flex-wrap items-center justify-between gap-3">
    <h1>{t('Ruang kerja')}</h1>
    {#if !open}<Button onclick={() => (creating = true)}>{t('Buat ruang kerja')}</Button>{/if}
  </div>

  {#if session.workspaces.length}
    <ul class="rows mt-6">
      {#each session.workspaces as w (w.id)}
        <li>
          <a href={'/w/' + w.slug} class="flex min-h-16 items-center gap-4 px-2 py-3 hover:bg-card md:min-h-20">
            <span class="min-w-0 truncate font-display text-lg font-bold tracking-tight md:text-2xl">{w.name}</span>
            <span class="hint ml-auto shrink-0">{t(roleNames[w.role])}</span>
          </a>
        </li>
      {/each}
    </ul>
  {:else}
    <p class="hint mt-2">{t('Buat ruang kerja untuk tim Anda, atau buka tautan undangan yang Anda terima.')}</p>
  {/if}

  {#if open}
    <Card.Root class="mt-6 max-w-md"><Card.Content><form onsubmit={submit} class="space-y-4">
      <h2>{t('Ruang kerja baru')}</h2>
      <Label>{t('Nama')}<Input maxlength={80} required bind:value={name} placeholder={t('Misalnya: Tim Produk')} /></Label>
      {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
      <div class="flex gap-2">
        <Button type="submit" disabled={busy}>{busy ? t('Membuat…') : t('Buat')}</Button>
        {#if session.workspaces.length}<Button variant="outline" onclick={() => (creating = false)}>{t('Batal')}</Button>{/if}
      </div>
    </form></Card.Content></Card.Root>
  {/if}
</main>
