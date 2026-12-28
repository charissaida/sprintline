<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { api, message } from '../lib/api'
  import Panel from '../lib/Panel.svelte'
  import { t } from '../lib/i18n.svelte'

  let { purpose }: { purpose: 'signup' | 'magic' | 'reset' } = $props()
  const text = {
    signup: { title: 'Buat akun', hint: 'Kami kirim tautan ke email Anda untuk melanjutkan pendaftaran.' },
    magic: { title: 'Masuk lewat email', hint: 'Kami kirim tautan masuk. Password tidak diperlukan.' },
    reset: { title: 'Atur ulang password', hint: 'Kami kirim tautan untuk membuat password baru.' },
  } as const
  let email = $state('')
  let error = $state('')
  let busy = $state(false)
  let sent = $state(false)

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      await api('POST', '/auth/email', { email, purpose })
      sent = true
    } catch (err) {
      error = message(err)
    }
    busy = false
  }
</script>

{#if sent}
  <Panel title={t('Periksa email Anda')}>
    <p role="status">{t('Jika')} <strong class="break-words">{email}</strong> {t('dapat digunakan, tautannya akan tiba sebentar lagi.')}</p>
    <p class="hint mt-3">{t('Tautan berlaku 30 menit. Periksa juga folder spam.')}</p>
    <Button variant="outline" class="mt-6 w-full" onclick={() => (sent = false)}>{t('Ganti email atau kirim ulang')}</Button>
  </Panel>
{:else}
  <Panel title={t(text[purpose].title)}>
    <p class="hint mb-4">{t(text[purpose].hint)}</p>
    <form onsubmit={submit} class="space-y-4">
      <Label>Email<Input type="email" autocomplete="email" required bind:value={email} /></Label>
      {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
      <Button type="submit" class="w-full" disabled={busy}>{busy ? t('Mengirim…') : t('Kirim tautan')}</Button>
    </form>
    <p class="mt-4 text-sm"><a class="link" href="/login">{t('Kembali ke halaman masuk')}</a></p>
  </Panel>
{/if}
