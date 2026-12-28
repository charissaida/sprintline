<script lang="ts">
  import { Checkbox } from '$lib/components/ui/checkbox'
  import { api, message } from './api'
  import { t, type Key } from './i18n.svelte'
  import { notify } from './notify'
  import { disablePush, enablePush, pushState, type PushState } from './push'
  import { session } from './state.svelte'

  const id = $props.id()
  let push = $state<PushState>()
  // Yang tampil di kotak centang: langsung mengikuti pilihan, lalu kembali ke keadaan sebenarnya jika gagal.
  let shown = $state({ email: !session.user?.email_off, push: false })
  let busy = $state(false)
  async function refresh() {
    push = await pushState().catch((): PushState => 'unsupported')
    shown = { email: !session.user?.email_off, push: push === 'on' }
  }
  refresh()
  // iPhone dan iPad baru menyediakan push setelah aplikasinya dipasang.
  const apple = /iPhone|iPad/.test(navigator.userAgent) || (/Mac/.test(navigator.userAgent) && navigator.maxTouchPoints > 1)
  const hints: Record<PushState, Key> = {
    on: 'Hanya untuk perangkat ini, juga saat aplikasi ditutup.',
    off: 'Hanya untuk perangkat ini, juga saat aplikasi ditutup.',
    denied: 'Diblokir di browser ini. Izinkan notifikasi untuk situs ini di pengaturan browser.',
    unsupported: apple ? 'Di iPhone dan iPad, tambahkan Sprintline ke Layar Utama lebih dulu.' : 'Browser ini tidak mendukung notifikasi push.',
  }

  async function run(fn: () => Promise<unknown>) {
    busy = true
    try {
      await fn()
    } catch (e) {
      notify(e instanceof DOMException ? t('Notifikasi push tidak dapat dinyalakan. Periksa koneksi Anda, lalu coba lagi.') : message(e), 'error')
    }
    await refresh()
    busy = false
  }
  async function setEmail(on: boolean) {
    await api('PATCH', '/me', { email_off: !on })
    session.user!.email_off = !on
  }
</script>

{#snippet row(key: string, title: string, hint: string, which: 'email' | 'push', disabled: boolean, change: (on: boolean) => Promise<unknown>)}
  <div class="flex items-center justify-between gap-4">
    <div>
      <label class="font-medium" for={id + key}>{title}</label>
      <p class="hint" id={id + key + 'h'}>{hint}</p>
    </div>
    <label class="grid size-11 shrink-0 place-items-center">
      <Checkbox id={id + key} class="size-5" aria-label={title} aria-describedby={id + key + 'h'} {disabled} bind:checked={() => shown[which], (on) => run(() => change((shown[which] = on)))} />
    </label>
  </div>
{/snippet}

<div class="space-y-3">
  {@render row('e', t('Notifikasi lewat email'), t('Dikirim jika belum Anda baca dalam 5 menit.'), 'email', busy, setEmail)}
  {@render row('p', t('Notifikasi push'), busy ? t('Menyimpan…') : push ? t(hints[push]) : t('Memuat…'), 'push', busy || (push !== 'on' && push !== 'off'), (on) => (on ? enablePush() : disablePush()))}
</div>
