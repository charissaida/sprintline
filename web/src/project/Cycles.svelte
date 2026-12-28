<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { Input } from '$lib/components/ui/input'
  import { Label } from '$lib/components/ui/label'
  import { api, message, type Cycle, type Issue } from '../lib/api'
  import { t } from '../lib/i18n.svelte'
  import { notify } from '../lib/notify'
  import { showDate, today, type ProjectData } from '../lib/project.svelte'
  import Burndown from './Burndown.svelte'
  import Progress from './Progress.svelte'

  let { data, canEdit, show }: { data: ProjectData; canEdit: boolean; show: (id: string) => void } = $props()
  const DAY = 86_400_000
  let form = $state<Cycle | null>(null)
  let busy = $state(false)
  let opened = $state<Record<string, boolean>>({})

  const cycles = $derived(data.detail!.cycles) // terbaru lebih dulu
  const current = $derived(cycles.filter((c) => c.end_date >= today()).reverse())
  const past = $derived(cycles.filter((c) => c.end_date < today()))
  const held = $derived.by(() => {
    const out = new Map<string, Issue[]>()
    for (const i of data.issues.values()) if (i.cycle_id) out.get(i.cycle_id)?.push(i) ?? out.set(i.cycle_id, [i])
    return out
  })
  const add = (day: string, n: number) => new Date(Date.parse(day) + n * DAY).toISOString().slice(0, 10)
  const days = (a: string, b: string) => (Date.parse(b) - Date.parse(a)) / DAY

  /** Sprint berikutnya menyambung yang terakhir dengan lama yang sama. Yang pertama dua minggu. */
  function fresh() {
    const last = cycles[0]
    const start = last && last.end_date >= today() ? add(last.end_date, 1) : today()
    form = { id: '', name: `Sprint ${cycles.length + 1}`, start_date: start, end_date: add(start, last ? days(last.start_date, last.end_date) : 13) }
  }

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
    const { id, ...body } = form!
    run(t('Sprint disimpan.'), () => (id ? api('PATCH', `${data.path}/cycles/${id}`, body) : api('POST', `${data.path}/cycles`, body)))
  }

  const remove = (c: Cycle) => confirm(t('Hapus {0}? Tugasnya tetap ada, tetapi tidak lagi masuk sprint.', c.name)) && run(t('Sprint dihapus.'), () => api('DELETE', `${data.path}/cycles/${c.id}`))

  function when(c: Cycle) {
    const now = today()
    if (c.end_date < now) return t('Berakhir')
    if (c.start_date > now) return t('Mulai dalam {0} hari', days(now, c.start_date))
    return c.end_date === now ? t('Hari terakhir') : t('Sisa {0} hari', days(now, c.end_date))
  }
</script>

{#snippet editor(f: Cycle)}
  <form onsubmit={save} class="grid gap-3 rounded-lg bg-card p-4 sm:grid-cols-2">
    <Label class="sm:col-span-2">{t('Nama')}<Input maxlength={80} required bind:value={f.name} /></Label>
    <Label>{t('Mulai')}<Input type="date" required bind:value={f.start_date} /></Label>
    <Label>{t('Selesai')}<Input type="date" required min={f.start_date} bind:value={f.end_date} /></Label>
    <div class="flex gap-2 sm:col-span-2">
      <Button type="submit" disabled={busy}>{t('Simpan')}</Button>
      <Button variant="outline" disabled={busy} onclick={() => (form = null)}>{t('Batal')}</Button>
    </div>
  </form>
{/snippet}

{#snippet body(c: Cycle)}
  {const list = $derived(held.get(c.id) ?? [])}
  <div class="mt-3"><Progress {data} issues={list} /></div>
  {#if !list.length}<p class="hint mt-3">{t('Belum ada tugas di sprint ini.')} {canEdit ? t('Pilih sprint di detail tugas atau di tampilan Tabel.') : ''}</p>{/if}
  {#if c.start_date <= today()}<Burndown {data} cycle={c} issues={list} />{/if}
  <div class="mt-2 -ml-2 flex flex-wrap">
    <button class="text-action" onclick={() => show(c.id)}>{t('Lihat tugas')}</button>
    {#if canEdit}
      <button class="text-action" disabled={busy} onclick={() => (form = { ...c })}>{t('Ubah')}</button>
      <button class="text-action" disabled={busy} onclick={() => remove(c)}>{t('Hapus')}</button>
    {/if}
  </div>
{/snippet}

<div class="min-h-0 flex-1 overflow-y-auto">
  <div class="max-w-4xl space-y-8 px-4 py-6 md:px-6">
    {#if form && !form.id}
      {@render editor(form)}
    {:else if !cycles.length}
      <div class="py-6">
        <h2>{t('Belum ada sprint')}</h2>
        <p class="hint mt-1 max-w-prose">{t('Sprint adalah periode kerja, misalnya dua minggu. Kumpulkan tugas yang ingin diselesaikan di dalamnya, lalu pantau sisanya setiap hari.')}</p>
        {#if canEdit}<Button class="mt-4" onclick={fresh}>{t('Buat sprint')}</Button>{/if}
      </div>
    {:else if canEdit}
      <div class="flex justify-end"><Button onclick={fresh}>{t('Sprint baru')}</Button></div>
    {/if}

    {#each current as c (c.id)}
      <section class="border-t-2 border-foreground pt-3" aria-label={c.name}>
        {#if form?.id === c.id}
          {@render editor(form)}
        {:else}
          <div class="flex flex-wrap items-baseline justify-between gap-x-4">
            <h2 class="min-w-0 break-words">{c.name}</h2>
            <p class="hint">{showDate(c.start_date)} – {showDate(c.end_date)}, <span class={c.start_date <= today() ? 'font-semibold text-mark' : ''}>{when(c)}</span></p>
          </div>
          {@render body(c)}
        {/if}
      </section>
    {/each}

    {#if past.length}
      <section>
        <h2>{t('Sprint sebelumnya')}</h2>
        <div class="rows mt-3">
          {#each past as c (c.id)}
            <details bind:open={() => opened[c.id] ?? false, (v) => (opened[c.id] = v)}>
              <summary class="flex min-h-12 flex-wrap items-center justify-between gap-x-4 px-1 py-2 hover:bg-card">
                <span class="min-w-0 font-medium break-words">{c.name}</span><span class="hint">{showDate(c.start_date)} – {showDate(c.end_date)}</span>
              </summary>
              {#if opened[c.id]}
                <div class="px-1 pb-4">{#if form?.id === c.id}{@render editor(form)}{:else}{@render body(c)}{/if}</div>
              {/if}
            </details>
          {/each}
        </div>
      </section>
    {/if}
  </div>
</div>
