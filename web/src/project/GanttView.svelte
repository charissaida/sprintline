<script lang="ts">
  import { Button } from '$lib/components/ui/button'
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { untrack } from 'svelte'
  import type { Issue } from '../lib/api'
  import { grouped, type GroupBy } from '../lib/filter'
  import { locale, t, type Key } from '../lib/i18n.svelte'
  import { addDays, byOrder, daysBetween, isClosed, isLate, monday, shifted, showDate, today, type ProjectData } from '../lib/project.svelte'
  import GroupPicker from './GroupPicker.svelte'
  import Virtual from './Virtual.svelte'

  let { data, issues, base, canEdit, by = $bindable() }: { data: ProjectData; issues: Issue[]; base: string; canEdit: boolean; by: GroupBy } = $props()
  const scales = { day: 32, week: 12, month: 4 } // lebar satu hari
  const scaleNames: Record<Scale, Key> = { day: 'Harian', week: 'Mingguan', month: 'Bulanan' }
  type Scale = keyof typeof scales
  type Span = { from: string; to: string }
  type Row = Span & { id: string } & ({ name: string; count: number; issue?: undefined } | { issue: Issue })
  const stored = localStorage.getItem('gantt-scale') as Scale
  let scale = $state<Scale>(stored in scales ? stored : 'week')
  const px = $derived(scales[scale])

  /** Tugas dengan satu tanggal saja menempati satu hari. */
  const span = (i: Pick<Issue, 'start_date' | 'due_date'>): Span => ({ from: (i.start_date ?? i.due_date)!, to: (i.due_date ?? i.start_date)! })
  const dated = $derived(issues.filter((i) => i.start_date || i.due_date))
  const least = (list: string[]) => list.reduce((a, b) => (a < b ? a : b))
  const most = (list: string[]) => list.reduce((a, b) => (a > b ? a : b))
  const rows = $derived(
    grouped(data, dated, by).flatMap(({ id, name, list }): Row[] => {
      const all = list.map((issue) => ({ id: id + issue.id, issue, ...span(issue) })).sort((a, b) => (a.from === b.from ? byOrder(a.issue, b.issue) : a.from < b.from ? -1 : 1))
      return [{ id: 'g' + id, name, count: list.length, from: all[0].from, to: most(all.map((r) => r.to)) }, ...all]
    }),
  )

  let width = $state(0)
  const now = today()
  // shortcut: garis waktu berhenti dua tahun sebelum dan sesudah hari ini, gambar hanya bagian yang terlihat jika proyek perlu lebih panjang.
  const first = $derived(monday(addDays(most([addDays(now, -730), least([now, ...rows.map((r) => r.from)])]), -14)))
  const total = $derived.by(() => {
    const last = least([addDays(now, 730), most([now, ...rows.map((r) => r.to)])])
    return Math.ceil(Math.max(daysBetween(first, last) + 28, width / px) / 7) * 7
  })
  const x = (d: string) => daysBetween(first, d) * px
  function bar({ from, to }: Span) {
    const left = Math.max(0, x(from))
    const right = Math.min(total * px, x(to) + px)
    return right > left ? { left, width: Math.max(8, right - left) } : null
  }
  const months = $derived.by(() => {
    const out: { id: string; left: number; width: number }[] = []
    for (let d = first; d < addDays(first, total); ) {
      const next = addDays(d.slice(0, 8) + '01', 32).slice(0, 8) + '01'
      out.push({ id: d, left: x(d), width: Math.min(total * px, x(next)) - x(d) })
      d = next
    }
    return out
  })
  const ticks = $derived(scale === 'month' ? [] : Array.from({ length: scale === 'day' ? total : total / 7 }, (_, i) => addDays(first, scale === 'day' ? i : i * 7)))
  const monthName = $derived(new Intl.DateTimeFormat(locale(), { month: 'short', year: 'numeric', timeZone: 'UTC' }))

  let scroller = $state<HTMLElement>()
  const toToday = () => scroller && (scroller.scrollLeft = x(now) - scroller.clientWidth / 5)
  $effect(() => {
    void [scale, scroller]
    untrack(toToday)
  })
  // Tanggal paling awal dapat berubah. Yang sedang dilihat tetap di tempatnya.
  let was = ''
  $effect(() => {
    if (was && scroller) scroller.scrollLeft += daysBetween(first, was) * untrack(() => px)
    was = first
  })

  type Edge = 'both' | 'start' | 'end'
  let drag = $state<{ id: string; edge: Edge; at: number; days: number } | null>(null)
  let dragged = false
  function moved(i: Issue, edge: Edge, n: number): Partial<Issue> {
    const { from, to } = span(i)
    if (edge === 'both') return shifted(i, n)
    return edge === 'start' ? { start_date: least([addDays(from, n), to]), due_date: to } : { start_date: from, due_date: most([addDays(to, n), from]) }
  }
  function grab(e: PointerEvent, i: Issue) {
    // Di layar sentuh jari dipakai untuk menggulir. Tanggal diubah dari detail tugas.
    if (!canEdit || e.button || e.pointerType === 'touch') return
    ;(e.currentTarget as Element).setPointerCapture(e.pointerId)
    drag = { id: i.id, edge: ((e.target as HTMLElement).dataset.edge as Edge) ?? 'both', at: e.clientX + scroller!.scrollLeft, days: 0 }
  }
  function pull(e: PointerEvent) {
    if (!drag) return
    drag.days = Math.round((e.clientX + scroller!.scrollLeft - drag.at) / px)
    if (drag.days) dragged = true
  }
  function release() {
    const d = drag
    drag = null
    const i = d && data.issues.get(d.id)
    if (i && d.days) {
      const next = moved(i, d.edge, d.days)
      const { from, to } = span(i)
      if (d.edge === 'both' || next.start_date !== from || next.due_date !== to) data.edit(i.id, next)
    }
    setTimeout(() => (dragged = false)) // setelah klik yang menyusul
  }
  const label = (i: Issue) => (i.start_date && i.due_date ? `${showDate(i.start_date)} – ${showDate(i.due_date)}` : i.due_date ? t('Tenggat {0}', showDate(i.due_date)) : t('Mulai {0}', showDate(i.start_date!)))

  const looks = { wait: 'border-2 border-foreground bg-card', run: 'bg-foreground', done: 'bg-input', late: 'bg-mark' }
  const legend: [keyof typeof looks, Key][] = [['wait', 'Belum mulai'], ['run', 'Berjalan'], ['done', 'Selesai'], ['late', 'Lewat tenggat']]
  const look = (i: Issue) => looks[isClosed(data, i) ? 'done' : isLate(data, i) ? 'late' : data.detail!.states.find((s) => s.id === i.state_id)?.group === 'started' ? 'run' : 'wait']
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (drag = null)} />

<div class="flex flex-wrap items-center gap-x-1 gap-y-1 px-4 pb-2 sm:gap-x-4 md:px-6">
  <GroupPicker bind:by />
  <NativeSelect variant="ghost" class="w-auto" aria-label={t('Skala waktu')} bind:value={scale} onchange={() => localStorage.setItem('gantt-scale', scale)}>
    {#each Object.entries(scaleNames) as [id, name] (id)}<option value={id}>{t(name)}</option>{/each}
  </NativeSelect>
  <Button variant="outline" onclick={toToday}>{t('Hari ini')}</Button>
  <span class="hint flex flex-wrap gap-x-4 gap-y-1">
    {#each legend as [id, name] (id)}<span class="flex items-center gap-1.5"><span class={['h-2.5 w-5 rounded-sm', looks[id]]}></span>{t(name)}</span>{/each}
  </span>
  {#if dated.length < issues.length}<p class="hint">{t('{0} tugas tanpa tanggal tidak tampil di sini.', issues.length - dated.length)} <a class="link" href={base + '/table'}>{t('Isi tanggal di Tabel')}</a></p>{/if}
</div>

{#if !dated.length}
  <p class="hint p-6 text-center">{t('Belum ada tugas yang punya tanggal mulai atau tenggat.')}</p>
{:else}
  <div class="flex min-h-0 flex-1 border-t border-border [--side:9rem] sm:[--side:18rem]" bind:clientWidth={width} style:--track={total * px + 'px'} style:--now={x(now) + 'px'} style:--week={px * 7 + 'px'}>
    <Virtual items={rows} size={44} key={(r) => r.id} wide="gantt gantt-lines">
      {#snippet header()}
        <div class="gantt sticky top-0 z-20 flex h-12 border-b-2 border-foreground bg-background" aria-hidden="true" {@attach (el: HTMLElement) => void (scroller = el.parentElement!)}>
          <span class="sticky left-0 z-10 w-(--side) shrink-0 bg-background"></span>
          <span class="relative flex-1 text-xs tabular-nums">
            {#each months as m (m.id)}<span class="absolute top-0 h-6 overflow-clip border-l border-input leading-6 font-bold whitespace-nowrap" style:left={m.left + 'px'} style:width={m.width + 'px'}><span class="sticky left-(--side) px-1.5">{monthName.format(new Date(m.id))}</span></span>{/each}
            {#each ticks as d (d)}<span class={['absolute top-6 leading-6', scale === 'day' ? 'w-8 text-center' : 'pl-1.5', d === now ? 'font-bold text-mark' : 'text-muted-foreground']} style:left={x(d) + 'px'}>{Number(d.slice(8))}</span>{/each}
          </span>
        </div>
      {/snippet}
      {#snippet row(r)}
        <div class="flex h-full">
          <div class={['sticky left-0 z-10 flex w-(--side) shrink-0 items-center border-r border-b border-border bg-background pr-2 pl-4 md:pl-6', !r.issue && 'gap-2 font-display font-bold']}>
            {#if r.issue}
              <a class="flex h-full min-w-0 flex-1 items-center text-sm hover:underline" href={`${base}/${r.issue.number}`} title={r.issue.title}><span class={['truncate', isClosed(data, r.issue) && 'text-muted-foreground']}>{r.issue.title}</span><span class="sr-only">, {label(r.issue)}</span></a>
            {:else}
              <span class="truncate">{r.name}</span><span class="text-muted-foreground tabular-nums">{r.count}</span>
            {/if}
          </div>
          <div class="relative flex-1 border-b border-border">
            {#if r.issue}
              {const i = $derived(r.issue)}
              {const live = $derived(drag?.id === i.id && drag.days ? { ...i, ...moved(i, drag.edge, drag.days) } : null)}
              {const b = $derived(bar(live ? span(live) : r))}
              {#if b}
                <!-- Isinya sama dengan tautan judul di kiri, jadi dilewati pembaca layar dan tombol Tab. -->
                <a
                  href={`${base}/${i.number}`}
                  tabindex="-1"
                  aria-hidden="true"
                  draggable="false"
                  title={live ? undefined : `${i.title}, ${label(i)}`}
                  class={['group absolute top-2.5 h-6 rounded-sm', canEdit && 'pointer-fine:cursor-grab', live && 'z-1 cursor-grabbing! opacity-80', look(i)]}
                  style:left={b.left + 'px'}
                  style:width={b.width + 'px'}
                  onpointerdown={(e) => grab(e, i)}
                  onpointermove={pull}
                  onpointerup={release}
                  onlostpointercapture={() => (drag = null)}
                  onclick={(e) => dragged && e.preventDefault()}
                >
                  {#if canEdit}
                    {#each ['start', 'end'] as edge (edge)}
                      <span data-edge={edge} class={['absolute inset-y-0 hidden w-2.5 cursor-ew-resize after:absolute after:inset-y-1 after:w-0.75 after:rounded-full after:bg-foreground after:opacity-0 group-hover:after:opacity-100 pointer-fine:block', edge === 'start' ? 'right-full after:right-0.5' : 'left-full after:left-0.5']}></span>
                    {/each}
                  {/if}
                  {#if live}<span class="absolute left-full ml-4 rounded-sm bg-foreground px-1.5 text-xs leading-6 font-medium whitespace-nowrap text-background">{label(live)}</span>{/if}
                </a>
              {/if}
            {:else}
              {const b = $derived(bar(r))}
              {#if b}<span class="absolute top-1/2 h-1 -translate-y-1/2 rounded-full bg-muted-foreground" style:left={b.left + 'px'} style:width={b.width + 'px'} title={`${showDate(r.from)} – ${showDate(r.to)}`}></span>{/if}
            {/if}
          </div>
        </div>
      {/snippet}
    </Virtual>
  </div>
{/if}
