<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { api, message } from '../lib/api'
  import Panel from '../lib/Panel.svelte'
  import { afterLogin } from '../lib/state.svelte'
  import { t } from '../lib/i18n.svelte'

  let email = $state('')
  let password = $state('')
  let error = $state('')
  let busy = $state(false)

  async function submit(e: SubmitEvent) {
    e.preventDefault()
    busy = true
    error = ''
    try {
      await api('POST', '/auth/login', { email, password })
      await afterLogin()
    } catch (err) {
      error = message(err)
    }
    busy = false
  }
</script>

<Panel title={t('Masuk ke Sprintline')}>
  <form onsubmit={submit} class="space-y-4">
    <Label>Email<Input type="email" autocomplete="username" required bind:value={email} /></Label>
    <Label>Password<Input type="password" autocomplete="current-password" required bind:value={password} /></Label>
    {#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
    <Button type="submit" class="w-full" disabled={busy}>{busy ? t('Memeriksa…') : t('Masuk')}</Button>
  </form>
  <div class="mt-4 flex flex-wrap justify-between gap-x-4 text-sm">
    <a class="link py-2" href="/magic">{t('Masuk lewat email')}</a>
    <a class="link py-2" href="/reset">{t('Lupa password')}</a>
  </div>
  <p class="hint mt-6 border-t border-border pt-4">{t('Belum punya akun?')} <a class="link" href="/signup">{t('Buat akun')}</a></p>
</Panel>
