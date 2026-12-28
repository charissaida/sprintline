<script lang="ts">
  import * as Card from '$lib/components/ui/card'
  import { Checkbox } from '$lib/components/ui/checkbox'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { api, message, newID, type Project, type Workspace } from '../lib/api'
  import { go, loadProjects, projects } from '../lib/state.svelte'
  import { t } from '../lib/i18n.svelte'

  let { workspace }: { workspace: Workspace } = $props()
  const list = $derived(projects.byWorkspace[workspace.id])
  let creating = $state(false)
  let id = newID()
  let name = $state('')
  let isPrivate = $state(false)
  let error = $state('')
  let busy = $state(false)
  const canCreate = $derived(workspace.role !== 'guest')
  const open = $derived(canCreate && (creating || list?.length === 0))

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      const p = await api<Project>('POST', `/workspaces/${workspace.id}/projects`, { id, name, network_type: isPrivate ? 'private' : 'public' })
      await loadProjects(workspace.id)
      go(`/w/${workspace.slug}/${p.identifier}`)
    } catch (err) {
      error = message(err)
    }
    busy = false
  }
</script>

<main class="w-full max-w-5xl px-4 py-6 md:px-10 md:py-10">
  <a class="hint hover:text-foreground hover:underline" href="/">{t('Semua ruang kerja')}</a>
  <div class="mt-1 flex flex-wrap items-center gap-3">
    <h1 class="mr-auto min-w-0 break-words">{workspace.name}</h1>
    {#if canCreate && !open && list}<Button onclick={() => (creating = true)}>{t('Proyek baru')}</Button>{/if}
  </div>
  {#if list?.length}
    <ul class="rows mt-6">
      {#each list as p (p.id)}
        <li>
          <a href={`/w/${workspace.slug}/${p.identifier}`} class="flex min-h-16 items-center gap-4 px-2 py-3 hover:bg-card md:min-h-20">
            <span class="w-14 shrink-0 truncate text-sm font-medium text-muted-foreground">{p.identifier}</span>
            <span class="min-w-0 flex-1"><span class="block truncate font-display text-lg font-bold tracking-tight md:text-2xl">{p.name}</span>{#if p.description}<span class="hint block truncate">{p.description}</span>{/if}</span>
            {#if p.network_type === 'private'}<span class="hint shrink-0">{t('Privat')}</span>{/if}
          </a>
        </li>
      {/each}
    </ul>
  {:else if list}
    <p class="hint mt-2">{canCreate ? t('Buat proyek pertama untuk mulai mencatat tugas.') : t('Belum ada proyek yang dibagikan kepada Anda.')}</p>
  {:else}
    <p class="hint mt-6" role="status">{t('Memuat…')}</p>
  {/if}
  {#if open}
    <Card.Root class="mt-6 max-w-md"><Card.Content><form onsubmit={submit} class="space-y-4">
      <h2>{t('Proyek baru')}</h2>
      <Label>{t('Nama')}<Input maxlength={80} placeholder={t('Misalnya: Aplikasi Kasir')} required bind:value={name} /></Label>
      <Label class="flex min-h-11 items-center gap-2 font-normal"><Checkbox bind:checked={isPrivate} />{t('Privat, hanya untuk orang yang ditambahkan')}</Label>
      {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
      <div class="flex gap-2">
        <Button type="submit" disabled={busy}>{busy ? t('Membuat…') : t('Buat')}</Button>
        {#if list?.length}<Button variant="outline" onclick={() => (creating = false)}>{t('Batal')}</Button>{/if}
      </div>
    </form></Card.Content></Card.Root>
  {/if}
</main>
