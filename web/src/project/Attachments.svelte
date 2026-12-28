<script lang="ts">
  import { Button, buttonVariants } from '$lib/components/ui/button'
  import { cn } from '$lib/utils'
  import { api, message, newID, type Attachment, type Issue } from '../lib/api'
  import { t } from '../lib/i18n.svelte'
  import { notify } from '../lib/notify'
  import type { ProjectData } from '../lib/project.svelte'
  import { session } from '../lib/state.svelte'
  import { fileSize, shrink } from './image'

  let { data, issue, files, canEdit, reload }: { data: ProjectData; issue: Issue; files: Attachment[]; canEdit: boolean; reload: () => Promise<unknown> } = $props()
  const MAX = 10 * 1024 * 1024
  let sending = $state('')
  const path = $derived(`${data.path}/issues/${issue.id}/attachments`)
  const link = (a: Attachment) => `/api${data.path}/attachments/${a.id}`
  const canDelete = (a: Attachment) => canEdit && (data.detail!.project.role === 'admin' || a.uploaded_by === session.user?.id)

  async function upload(input: HTMLInputElement) {
    const list = [...(input.files ?? [])]
    input.value = ''
    for (const f of list) {
      sending = f.name
      try {
        const { blob, name } = await shrink(f)
        if (blob.size > MAX) throw new Error(t('Ukuran berkas maksimal 10 MB.'))
        await api('POST', `${path}?${new URLSearchParams({ id: newID(), name })}`, blob)
      } catch (e) {
        notify(`${f.name}: ${message(e)}`, 'error')
      }
      await reload()
    }
    sending = ''
  }

  async function remove(a: Attachment) {
    if (!confirm(t('Hapus lampiran {0}?', a.name))) return
    await api('DELETE', `${path}/${a.id}`).catch((e) => notify(message(e), 'error'))
    await reload()
  }
</script>

{#if files.length || canEdit}
  <section class="border-t border-border pt-4">
    <h2>{t('Lampiran')}</h2>
    {#each files as a (a.id)}
      <div class="flex min-h-14 items-center gap-3 border-b border-border py-1">
        <a class="flex min-h-11 min-w-0 flex-1 items-center gap-3 hover:underline" href={link(a)} target="_blank" rel="noopener">
          {#if a.type.startsWith('image/')}<img src={link(a)} alt="" width="48" height="48" loading="lazy" class="size-12 shrink-0 rounded-sm bg-border object-cover" />{/if}
          <span class="min-w-0"><span class="block truncate">{a.name}</span><span class="hint block">{fileSize(a.size)}</span></span>
        </a>
        {#if canDelete(a)}<Button variant="destructive" aria-label={t('Hapus lampiran {0}', a.name)} onclick={() => remove(a)}>{t('Hapus')}</Button>{/if}
      </div>
    {/each}
    {#if canEdit}
      <label class={cn(buttonVariants({ variant: 'outline' }), 'mt-2 cursor-pointer has-focus-visible:ring-3 has-focus-visible:ring-ring has-disabled:cursor-not-allowed has-disabled:opacity-60')}>
        {sending ? t('Mengunggah…') : t('Unggah berkas')}
        <input type="file" multiple class="sr-only" disabled={!!sending} onchange={(e) => upload(e.currentTarget)} />
      </label>
      <p class="hint mt-1" role="status">{sending || t('Maksimal 10 MB per berkas. Gambar besar diperkecil otomatis.')}</p>
    {/if}
  </section>
{/if}
