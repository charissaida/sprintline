<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { api, message, type Issue, type Module } from '../lib/api'
  import { t } from '../lib/i18n.svelte'
  import { notify } from '../lib/notify'
  import { showDate, today, type ProjectData } from '../lib/project.svelte'
  import Picker from './Picker.svelte'
  import Progress from './Progress.svelte'

  let { data, canEdit, show }: { data: ProjectData; canEdit: boolean; show: (id: string) => void } = $props()
  let form = $state<Module | null>(null)
  let busy = $state(false)

  const people = $derived(new Map(data.detail!.people.map((p) => [p.user_id, p.name])))
  const held = $derived.by(() => {
    const closed = new Set(data.detail!.states.filter((s) => s.group === 'completed' || s.group === 'cancelled').map((s) => s.id))
    const out = new Map<string, { list: Issue[]; open: number }>()
    for (const i of data.issues.values()) {
      if (!i.module_id) continue
      const m = out.get(i.module_id) ?? { list: [], open: 0 }
      m.list.push(i)
      if (!closed.has(i.state_id)) m.open++
      out.set(i.module_id, m)
    }
    return out
  })

  async function run(done: string, fn: () => Promise<unknown>) {
    busy = true
    try {
      await fn()
      notify(done)
      form = null
    } catch (e) {
      notify(message(e), 'error')
    }
    await data.loadDetail().catch(() => {})
    busy = false
  }

  function save(e: SubmitEvent) {
    e.preventDefault()
    const { id, name, target_date, lead_id, members } = form!
    // Orang yang aksesnya sudah dicabut dilepas, karena server menolaknya.
    const body = { name, target_date: target_date || null, lead_id: lead_id && people.has(lead_id) ? lead_id : null, members: members.filter((m) => people.has(m)) }
    run(t('Modul disimpan.'), () => (id ? api('PATCH', `${data.path}/modules/${id}`, body) : api('POST', `${data.path}/modules`, body)))
  }

  const fresh = () => (form = { id: '', name: '', lead_id: null, target_date: null, members: [] })
  const remove = (m: Module) => confirm(t('Hapus {0}? Tugasnya tetap ada, tetapi tidak lagi masuk modul.', m.name)) && run(t('Modul dihapus.'), () => api('DELETE', `${data.path}/modules/${m.id}`))
</script>

{#snippet editor(f: Module)}
  <form onsubmit={save} class="grid gap-3 rounded-lg bg-card p-4 sm:grid-cols-2">
    <Label class="sm:col-span-2">{t('Nama')}<Input maxlength={80} required placeholder={t('Misalnya {0}', t('Pembayaran'))} bind:value={f.name} /></Label>
    <Label>
      {t('Penanggung jawab')}
      <NativeSelect bind:value={() => (f.lead_id && people.has(f.lead_id) ? f.lead_id : ''), (v) => (f.lead_id = v || null)}>
        <option value="">{t('Belum ditugaskan')}</option>
        {#each data.detail!.people as p (p.user_id)}<option value={p.user_id}>{p.name}</option>{/each}
      </NativeSelect>
    </Label>
    <Label>{t('Target selesai')}<Input type="date" bind:value={() => f.target_date ?? '', (v) => (f.target_date = v || null)} /></Label>
    <div class="sm:col-span-2">
      <Picker label={t('Orang yang mengerjakan')} empty={t('Belum ada')} options={data.detail!.people.map((p) => ({ id: p.user_id, name: p.name }))} selected={f.members} disabled={busy} toggle={(id) => (f.members = f.members.includes(id) ? f.members.filter((m) => m !== id) : [...f.members, id])} />
    </div>
    <div class="flex gap-2 sm:col-span-2">
      <Button type="submit" disabled={busy}>{t('Simpan')}</Button>
      <Button variant="outline" disabled={busy} onclick={() => (form = null)}>{t('Batal')}</Button>
    </div>
  </form>
{/snippet}

<div class="min-h-0 flex-1 overflow-y-auto">
  <div class="max-w-4xl space-y-6 px-4 py-6 md:px-6">
    {#if form && !form.id}
      {@render editor(form)}
    {:else if !data.detail!.modules.length}
      <div class="py-6">
        <h2>{t('Belum ada modul')}</h2>
        <p class="hint mt-1 max-w-prose">{t('Modul mengumpulkan tugas untuk satu fitur atau tahap proyek, dan boleh berjalan melewati beberapa sprint.')}</p>
        {#if canEdit}<Button class="mt-4" onclick={fresh}>{t('Buat modul')}</Button>{/if}
      </div>
    {:else if canEdit}
      <div class="flex justify-end"><Button onclick={fresh}>{t('Modul baru')}</Button></div>
    {/if}

    {#if data.detail!.modules.length}
      <ul class="rows">
        {#each data.detail!.modules as m (m.id)}
          {const own = $derived(held.get(m.id))}
          {const names = $derived(m.members.flatMap((id) => people.get(id) ?? []))}
          <li class="py-4">
            {#if form?.id === m.id}
              {@render editor(form)}
            {:else}
              <div class="flex flex-wrap items-start justify-between gap-x-6 gap-y-3">
                <div class="min-w-0 flex-1 basis-56">
                  <h2 class="break-words">{m.name}</h2>
                  <p class="hint">
                    {(m.lead_id && people.get(m.lead_id)) || t('Belum ada penanggung jawab')}{#if m.target_date}{const late = $derived(m.target_date < today() && !!own?.open)}, <span class={late ? 'font-semibold text-destructive' : ''}>{late ? t('Lewat') : t('target')} {showDate(m.target_date)}</span>{/if}
                  </p>
                  {#if names.length}<p class="hint">{t('Dikerjakan {0}', names.join(', '))}</p>{/if}
                </div>
                {#if own}<Progress {data} issues={own.list} />{:else}<p class="hint sm:w-72">{t('Belum ada tugas di modul ini.')}</p>{/if}
              </div>
              <div class="-ml-2 flex flex-wrap">
                <button class="text-action" onclick={() => show(m.id)}>{t('Lihat tugas')}</button>
                {#if canEdit}
                  <button class="text-action" disabled={busy} onclick={() => (form = { ...m })}>{t('Ubah')}</button>
                  <button class="text-action" disabled={busy} onclick={() => remove(m)}>{t('Hapus')}</button>
                {/if}
              </div>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</div>
