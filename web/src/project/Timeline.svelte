<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { describe, person } from '../lib/activity'
  import { api, message, newID, type Comment as CommentData, type Issue, type Timeline } from '../lib/api'
  import { locale, t } from '../lib/i18n.svelte'
  import { notify } from '../lib/notify'
  import { initials, mentionable, type ProjectData } from '../lib/project.svelte'
  import { session } from '../lib/state.svelte'
  import Comment from './Comment.svelte'

  let { data, issue, timeline, reload, dirty = $bindable(false) }: { data: ProjectData; issue: Issue; timeline: Timeline; reload: () => Promise<unknown>; dirty?: boolean } = $props()
  let writing = $state(false)
  let editing = $state('')
  let id = newID()
  const path = $derived(`${data.path}/issues/${issue.id}/comments`)
  const time = $derived(new Intl.DateTimeFormat(locale(), { dateStyle: 'medium', timeStyle: 'short' }))
  const isMine = (c: CommentData) => c.author_id === session.user?.id
  const people = $derived(mentionable(data))

  type Item = { id: string; at: number; comment?: CommentData; text?: string }
  const items = $derived.by(() => {
    const list: Item[] = [
      ...timeline.comments.map((c) => ({ id: c.id, at: c.created_at, comment: c })),
      ...timeline.activities.map((a) => ({ id: a.id, at: a.created_at, text: describe(a, data.detail!.project.identifier) })),
    ].sort((a, b) => a.at - b.at || (a.id < b.id ? -1 : 1))
    return [{ id: 'new', at: issue.created_at, text: t('{0} membuat tugas ini', person(timeline.creator)) }, ...list]
  })

  async function run(fn: () => Promise<unknown>) {
    try {
      await fn()
      await reload()
      return true
    } catch (e) {
      notify(message(e), 'error')
      return false
    }
  }

  // ID tetap sama sampai berhasil, agar pengiriman ulang tidak menggandakan komentar.
  const create = async (body: string) => {
    const ok = await run(() => api('POST', path, { id, body }))
    if (ok) {
      writing = false
      id = newID()
    }
    return ok
  }
  const update = async (c: CommentData, body: string) => {
    const ok = await run(() => api('PATCH', `${path}/${c.id}`, { version: c.version, body }))
    if (ok) editing = ''
    return ok
  }
  const remove = (c: CommentData) => confirm(t('Hapus komentar ini?')) && run(() => api('DELETE', `${path}/${c.id}`))
</script>

<section class="border-t border-border pt-4">
  <h2>{t('Aktivitas')}</h2>
  {#if timeline.more}<p class="hint mt-2">{t('Riwayat yang lebih lama tidak ditampilkan.')}</p>{/if}
  <ol class="mt-3 space-y-3">
    {#each items as { id: key, at, comment: c, text } (key)}
      {#if c}
        <li class="flex gap-3 py-1">
          <span class="grid size-8 shrink-0 place-items-center rounded-full bg-primary text-xs font-semibold text-primary-foreground" aria-hidden="true">{initials(person(c.author))}</span>
          <div class="min-w-0 flex-1">
            <p class="text-sm"><strong class="font-semibold">{person(c.author)}</strong> <span class="text-muted-foreground"><time datetime={new Date(c.created_at).toISOString()}>{time.format(c.created_at)}</time>{c.version > 1 ? ', ' + t('diubah') : ''}</span></p>
            {#if editing === c.id}
              <div class="mt-1"><Comment value={c.body} {people} submit="Simpan" send={(v) => update(c, v)} cancel={() => (editing = '')} bind:dirty /></div>
            {:else}
              <!-- Sudah dibersihkan server, lihat internal/api/html.go. -->
              <div class="prose mt-0.5">{@html c.body}</div>
              {#if !writing && !editing}
                <div class="-ml-2 flex">
                  {#if isMine(c)}<button class="text-action" onclick={() => (editing = c.id)}>{t('Ubah')}</button>{/if}
                  {#if isMine(c) || data.detail!.project.role === 'admin'}<button class="text-action" onclick={() => remove(c)}>{t('Hapus')}</button>{/if}
                </div>
              {/if}
            {/if}
          </div>
        </li>
      {:else}
        <li class="flex gap-3 text-sm text-muted-foreground">
          <span class="mt-2 ml-2.5 h-1 w-3 shrink-0 rounded-full bg-input" aria-hidden="true"></span>
          <span class="ml-2.5 min-w-0 break-words">{text}, <time datetime={new Date(at).toISOString()}>{time.format(at)}</time></span>
        </li>
      {/if}
    {/each}
  </ol>
  <div class="mt-4">
    {#if writing}
      <Comment {people} submit="Kirim" send={create} cancel={() => (writing = false)} bind:dirty />
    {:else if !editing}
      <Button variant="outline" class="w-full justify-start font-normal text-muted-foreground" onclick={() => (writing = true)}>{t('Tulis komentar')}</Button>
    {/if}
  </div>
</section>
