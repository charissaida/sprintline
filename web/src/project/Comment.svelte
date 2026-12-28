<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { t, type Key } from '../lib/i18n.svelte'
  import type { Named } from '../lib/mention'

  // Editor diunduh saat komponen ini pertama kali tampil, yaitu ketika orang mulai menulis.
  let { value = '', people, submit, send, cancel, dirty = $bindable(false) }: { value?: string; people: Named[]; submit: Key; send: (html: string) => Promise<boolean>; cancel: () => void; dirty?: boolean } = $props()
  // svelte-ignore state_referenced_locally
  let html = $state(value)
  let busy = $state(false)
  $effect(() => {
    dirty = html !== value
    return () => (dirty = false)
  })

  async function save() {
    busy = true
    if (!(await send(html))) busy = false
  }
</script>

{#await import('../lib/Editor.svelte')}
  <p class="hint" role="status">{t('Memuat…')}</p>
{:then m}
  <m.default {value} {people} label={t('Komentar')} onchange={(v) => (html = v)} />
{:catch}
  <p role="alert" class="text-sm text-destructive">{t('Editor tidak dapat dimuat. Periksa koneksi Anda.')}</p>
{/await}
<div class="mt-2 flex gap-2">
  <Button disabled={busy || !html || html === value} onclick={save}>{busy ? t('Mengirim…') : t(submit)}</Button>
  <Button variant="outline" disabled={busy} onclick={cancel}>{t('Batal')}</Button>
</div>
