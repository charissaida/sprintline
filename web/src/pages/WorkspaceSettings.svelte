<script lang="ts">
  import * as Card from '$lib/components/ui/card'
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { api, message, read, roleNames, type Invitation, type Member, type Role, type Workspace } from '../lib/api'
  import LangSetting from '../lib/LangSetting.svelte'
  import { notify } from '../lib/notify'
  import { go, refresh, session } from '../lib/state.svelte'
  import { locale, t } from '../lib/i18n.svelte'

  let { id }: { id: string } = $props()
  let name = $state('')
  let slug = $state('')
  type Data = { workspace: Workspace; members: Member[]; invitations?: Invitation[] }
  let data = $state<Data | null>(null)
  let error = $state('')
  let busy = $state(false)
  let email = $state('')
  let role = $state<Role>('member')
  let linkRole = $state<Role>('member')
  let maxUses = $state(10)
  let link = $state('')
  const path = $derived('/workspaces/' + encodeURIComponent(id))
  const admin = $derived(data?.workspace.role === 'admin')
  const date = $derived(new Intl.DateTimeFormat(locale(), { dateStyle: 'medium' }))

  async function load() {
    data = await read<Data>(path)
  }
  load().then(
    () => ((name = data!.workspace.name), (slug = data!.workspace.slug)),
    (e) => (error = message(e)),
  )

  function rename(e: SubmitEvent) {
    e.preventDefault()
    run(t('Pengaturan disimpan.'), async () => {
      await api('PATCH', path, { name, slug })
      go(`/w/${slug}/settings`, true) // alamat lama langsung diganti sebelum daftar dimuat ulang
      await refresh()
    })
  }

  /** Setelah gagal pun data dimuat ulang, agar layar selalu sesuai dengan server. */
  async function run(done: string, fn: () => Promise<unknown>) {
    busy = true
    try {
      await fn()
      notify(done)
    } catch (e) {
      notify(message(e), 'error')
    }
    await load().catch(() => {})
    busy = false
  }

  function invite(e: SubmitEvent) {
    e.preventDefault()
    const to = email
    run(t('Undangan untuk {0} sedang dikirim.', to), async () => {
      await api('POST', path + '/invitations', { email: to, role })
      email = ''
    })
  }

  function makeLink(e: SubmitEvent) {
    e.preventDefault()
    run(t('Tautan dibuat. Salin sekarang, karena tidak akan ditampilkan lagi.'), async () => {
      link = (await api<{ url: string }>('POST', path + '/invitations', { role: linkRole, max_uses: maxUses })).url
    })
  }

  async function copy() {
    try {
      await navigator.clipboard.writeText(link)
      notify(t('Tautan disalin.'))
    } catch {
      notify(t('Tautan tidak dapat disalin otomatis. Salin dari kolomnya.'), 'error')
    }
  }

  async function remove(m: Member) {
    const self = m.user_id === session.user?.id
    if (!confirm(self ? t('Tinggalkan ruang kerja ini?') : t('Keluarkan {0} dari ruang kerja ini? Tautan undangan yang masih aktif ikut dicabut.', m.name))) return
    if (!self) return run(t('{0} dikeluarkan.', m.name), () => api('DELETE', `${path}/members/${m.user_id}`))
    busy = true
    try {
      await api('DELETE', `${path}/members/${m.user_id}`)
      await refresh()
      go('/', true)
    } catch (e) {
      notify(message(e), 'error')
    }
    busy = false
  }
</script>

{#snippet roles(withAdmin: boolean)}
  <option value="member">{t('Anggota')}</option>
  <option value="guest">{t('Tamu')}</option>
  {#if withAdmin}<option value="admin">Admin</option>{/if}
{/snippet}

<main class="w-full max-w-5xl px-4 py-6 md:px-10 md:py-10">
  <a class="hint hover:text-foreground hover:underline" href={'/w/' + (data?.workspace.slug ?? id)}>{t('Kembali ke proyek')}</a>
  {#if error}<p role="alert" class="mt-4 text-destructive">{error}</p>{/if}
  {#if data}
    <h1 class="mt-4 break-words">{t('Pengaturan {0}', data.workspace.name)}</h1>
    <div class="mt-6 border-t-2 border-foreground pt-4"><LangSetting /></div>
    {#await import('../lib/NotifySetting.svelte') then m}<div class="mt-3"><m.default /></div>{/await}

    {#if admin}
      <Card.Root class="mt-6"><Card.Content><form onsubmit={rename} class="grid gap-4 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
        <Label>{t('Nama ruang kerja')}<Input maxlength={80} required bind:value={name} /></Label>
        <Label>{t('Alamat (/w/…)')}<Input minlength={3} maxlength={40} pattern="[a-z0-9][a-z0-9\-]*[a-z0-9]" title={t('Huruf kecil, angka, atau tanda hubung')} autocapitalize="none" required bind:value={slug} /></Label>
        <Button type="submit" disabled={busy}>{t('Simpan')}</Button>
      </form></Card.Content></Card.Root>
    {/if}

    <section class="mt-8">
      <h2>{t('Anggota ({0})', data.members.length)}</h2>
      <ul class="rows mt-3">
        {#each data.members as m (m.user_id)}
          <li class="flex flex-wrap items-center gap-3 px-4 py-3">
            <div class="min-w-0 flex-1 basis-48">
              <span class="block truncate font-medium">{m.name}{m.user_id === session.user?.id ? ' ' + t('(Anda)') : ''}</span>
              <span class="hint block truncate">{m.email}</span>
            </div>
            {#if admin}
              <NativeSelect class="w-auto"
               
                aria-label={`Role ${m.name}`}
                disabled={busy}
                value={m.role}
                onValueChange={(r) => run(t('Role {0} diubah.', m.name), () => api('PATCH', `${path}/members/${m.user_id}`, { role: r }))}
              >{@render roles(true)}</NativeSelect>
            {:else}<span class="hint">{t(roleNames[m.role])}</span>{/if}
            {#if admin || m.user_id === session.user?.id}
              <Button variant="destructive" disabled={busy} onclick={() => remove(m)}>{m.user_id === session.user?.id ? t('Tinggalkan') : t('Keluarkan')}</Button>
            {/if}
          </li>
        {/each}
      </ul>
    </section>

    {#if admin}
      <section class="mt-8 grid gap-4 md:grid-cols-2">
        <Card.Root><Card.Content><form onsubmit={invite} class="space-y-4">
          <h2>{t('Undang lewat email')}</h2>
          <Label>Email<Input type="email" required bind:value={email} /></Label>
          <Label>Role<NativeSelect bind:value={role}>{@render roles(true)}</NativeSelect></Label>
          <Button type="submit" disabled={busy}>{t('Kirim undangan')}</Button>
        </form></Card.Content></Card.Root>
        <Card.Root><Card.Content><form onsubmit={makeLink} class="space-y-4">
          <h2>{t('Undang lewat tautan')}</h2>
          <div class="grid grid-cols-2 gap-3">
            <Label>Role<NativeSelect bind:value={linkRole}>{@render roles(false)}</NativeSelect></Label>
            <Label>{t('Batas orang')}<Input type="number" min="1" max="500" required bind:value={maxUses} /></Label>
          </div>
          <Button type="submit" variant="outline" disabled={busy}>{t('Buat tautan')}</Button>
          {#if link}
            <div class="flex items-end gap-2">
              <Label class="min-w-0 flex-1">{t('Tautan undangan')}<Input readonly value={link} onfocus={(e) => e.currentTarget.select()} /></Label>
              <Button onclick={copy}>{t('Salin')}</Button>
            </div>
          {/if}
        </form></Card.Content></Card.Root>
      </section>

      {#if data.invitations?.length}
        <section class="mt-8">
          <h2>{t('Undangan aktif')}</h2>
          <ul class="rows mt-3">
            {#each data.invitations as i (i.id)}
              <li class="flex flex-wrap items-center gap-3 px-4 py-3">
                <div class="min-w-0 flex-1 basis-48">
                  <span class="block truncate font-medium">{i.email || t('Tautan, terpakai {0} dari {1}', i.use_count, i.max_uses)}</span>
                  <span class="hint">{t('{0}, berlaku sampai {1}', t(roleNames[i.role]), date.format(i.expires_at))}</span>
                </div>
                <Button variant="destructive" disabled={busy} onclick={() => run(t('Undangan dicabut.'), () => api('DELETE', `${path}/invitations/${i.id}`))}>{t('Cabut')}</Button>
              </li>
            {/each}
          </ul>
        </section>
      {/if}
    {/if}
  {:else if !error}
    <p class="hint mt-6" role="status">{t('Memuat…')}</p>
  {/if}
</main>
