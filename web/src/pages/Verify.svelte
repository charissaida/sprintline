<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { api, message } from '../lib/api'
  import Panel from '../lib/Panel.svelte'
  import { afterLogin, takeToken } from '../lib/state.svelte'
  import { t } from '../lib/i18n.svelte'

  type Info = { email: string; purpose: 'signup' | 'magic' | 'reset' }
  const token = takeToken()
  const titles = { signup: 'Selesaikan pendaftaran', magic: 'Masuk ke Sprintline', reset: 'Buat password baru' } as const
  let info = $state<Info | null>(null)
  let invalid = $state('')
  let name = $state('')
  let password = $state('')
  let error = $state('')
  let busy = $state(false)

  api<Info>('POST', '/auth/check', { token }).then(
    (r) => (info = r),
    (e) => (invalid = message(e)),
  )

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      await api('POST', '/auth/complete', { token, name, password })
      await afterLogin()
    } catch (err) {
      error = message(err)
    }
    busy = false
  }
</script>

{#if invalid}
  <Panel title={t('Tautan tidak dapat dipakai')}>
    <p>{invalid}</p>
    <p class="mt-4"><a class="link" href="/login">{t('Minta tautan baru dari halaman masuk')}</a></p>
  </Panel>
{:else if info}
  <Panel title={t(titles[info.purpose])}>
    <p class="hint mb-4 break-words">{t('Akun: {0}', info.email)}</p>
    <form onsubmit={submit} class="space-y-4">
      {#if info.purpose === 'signup'}
        <Label>{t('Nama')}<Input autocomplete="name" maxlength={80} required bind:value={name} /></Label>
      {/if}
      {#if info.purpose !== 'magic'}
        <input type="hidden" autocomplete="username" value={info.email} />
        <Label>
          Password
          <Input type="password" autocomplete="new-password" minlength={10} maxlength={200} required aria-describedby="pw" bind:value={password} />
        </Label>
        <p id="pw" class="hint">{t('Minimal 10 karakter. Kalimat pendek lebih mudah diingat.')}</p>
      {/if}
      {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
      <Button type="submit" class="w-full" disabled={busy}>{busy ? t('Memproses…') : info.purpose === 'magic' ? t('Masuk') : t('Simpan dan masuk')}</Button>
    </form>
  </Panel>
{:else}
  <p class="hint p-8 text-center" role="status">{t('Memeriksa tautan…')}</p>
{/if}
