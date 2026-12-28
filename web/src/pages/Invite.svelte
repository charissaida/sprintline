<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { api, message, roleNames, type Role } from '../lib/api'
  import Panel from '../lib/Panel.svelte'
  import { go, pendingInvite, refresh, session, takeToken } from '../lib/state.svelte'
  import { t } from '../lib/i18n.svelte'

  const token = takeToken() || pendingInvite.get() || ''
  let info = $state<{ workspace: string; role: Role; email: string } | null>(null)
  let invalid = $state('')
  let error = $state('')
  let busy = $state(false)

  api<{ workspace: string; role: Role; email: string }>('POST', '/invitations/preview', { token }).then(
    (r) => {
      info = r
      if (!session.user) pendingInvite.set(token)
    },
    (e) => {
      pendingInvite.clear()
      invalid = message(e)
    },
  )

  async function accept() {
    busy = true
    error = ''
    try {
      const r = await api<{ workspace_id: string }>('POST', '/invitations/accept', { token })
      pendingInvite.clear()
      await refresh()
      go('/w/' + (session.workspaces.find((w) => w.id === r.workspace_id)?.slug ?? ''), true)
    } catch (err) {
      error = message(err)
    }
    busy = false
  }

  function dismiss() {
    pendingInvite.clear()
    go('/', true)
  }
</script>

{#if invalid}
  <Panel title={t('Undangan tidak dapat dipakai')}>
    <p>{invalid}</p>
    <p class="mt-4"><a class="link" href="/">{t('Ke halaman utama')}</a></p>
  </Panel>
{:else if info}
  <Panel title={t('Bergabung ke {0}', info.workspace)}>
    <p>{t('Anda diundang sebagai')} <strong>{t(roleNames[info.role])}</strong>.</p>
    {#if info.email}<p class="hint mt-2 break-words">{t('Undangan ini khusus untuk {0}.', info.email)}</p>{/if}
    {#if session.user}
      <p class="hint mt-2 break-words">{t('Anda masuk sebagai {0}.', session.user.email)}</p>
      {#if error}<p role="alert" class="mt-4 text-sm text-destructive">{error}</p>{/if}
      <Button class="mt-6 w-full" onclick={accept} disabled={busy}>{t('Bergabung')}</Button>
      <Button variant="outline" class="mt-2 w-full" onclick={dismiss} disabled={busy}>{t('Tidak sekarang')}</Button>
    {:else}
      <Button class="mt-6 w-full" href="/login">{t('Masuk untuk bergabung')}</Button>
      <Button variant="outline" class="mt-2 w-full" href="/signup">{t('Buat akun')}</Button>
    {/if}
  </Panel>
{:else}
  <p class="hint p-8 text-center" role="status">{t('Memeriksa undangan…')}</p>
{/if}
