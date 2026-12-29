<script lang="ts">
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import { Button } from '$lib/components/ui/button'
  import type { Issue } from '../lib/api'
  import { locale, t } from '../lib/i18n.svelte'
  import { addDays, byOrder, daysBetween, isClosed, isLate, monday, shifted, today, type ProjectData } from '../lib/project.svelte'
  import Meta from './Meta.svelte'
  import PriorityMark from './PriorityMark.svelte'

  let { data, issues, base, canEdit }: { data: ProjectData; issues: Issue[]; base: string; canEdit: boolean } = $props()
  const CHIPS = 3
  const PAGE = 40
  let month = $state(today().slice(0, 7))
  let picked = $state(today()) // kosong berarti tugas tanpa tenggat
  let limit = $state(PAGE)

  const byDay = $derived.by(() => {
    const out = new Map<string, Issue[]>()
    for (const i of issues) {
      if (!i.due_date && isClosed(data, i)) continue
      const day = i.due_date ?? ''
      out.get(day)?.push(i) ?? out.set(day, [i])
    }
    for (const list of out.values()) list.sort(byOrder)
    return out
  })
  const days = $derived.by(() => {
    const start = monday(month + '-01')
    const weeks = Math.ceil(daysBetween(start, nextMonth(1)) / 7)
    return Array.from({ length: weeks * 7 }, (_, i) => addDays(start, i))
  })
  const format = $derived((d: string, o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(locale(), { ...o, timeZone: 'UTC' }).format(new Date(d)))
  const full = $derived((d: string) => format(d, { weekday: 'long', day: 'numeric', month: 'long' }))
  const list = $derived(byDay.get(picked) ?? [])
  const undated = $derived(byDay.get('')?.length ?? 0)

  function nextMonth(n: number) {
    const [y, m] = month.split('-').map(Number)
    return new Date(Date.UTC(y, m - 1 + n, 1)).toISOString().slice(0, 10)
  }
  function pick(day: string) {
    picked = day
    limit = PAGE
  }

  let drag = $state('')
  let over = $state('')
  function drop(e: DragEvent, day: string) {
    const i = data.issues.get(drag)
    drag = over = ''
    if (!i) return
    e.preventDefault()
    if (i.due_date === day) return
    if (i.due_date) data.edit(i.id, shifted(i, daysBetween(i.due_date, day)))
    else data.edit(i.id, { due_date: day, ...(i.start_date && i.start_date > day && { start_date: day }) })
  }
  const source = (i: Issue) => ({
    draggable: canEdit,
    ondragstart: (e: DragEvent) => {
      drag = i.id
      e.dataTransfer!.effectAllowed = 'move'
    },
    ondragend: () => (drag = over = ''),
  })
</script>

<div class="min-h-0 flex-1 overflow-y-auto px-4 pb-6 md:px-6 lg:grid lg:grid-cols-[minmax(0,1fr)_19rem] lg:items-start lg:gap-6">
  <section aria-label={t('Kalender')}>
    <div class="flex flex-wrap items-center gap-1 pb-2">
      <h2 class="mr-auto text-xl" aria-live="polite">{format(month, { month: 'long', year: 'numeric' })}</h2>
      {#if undated}<button class="text-action" aria-pressed={picked === ''} onclick={() => pick('')}>{t('{0} tanpa tenggat', undated)}</button>{/if}
      <Button variant="outline" onclick={() => ((month = today().slice(0, 7)), pick(today()))}>{t('Hari ini')}</Button>
      <Button variant="ghost" size="icon" aria-label={t('Bulan sebelumnya')} onclick={() => (month = nextMonth(-1).slice(0, 7))}><ChevronLeft aria-hidden="true" /></Button>
      <Button variant="ghost" size="icon" aria-label={t('Bulan berikutnya')} onclick={() => (month = nextMonth(1).slice(0, 7))}><ChevronRight aria-hidden="true" /></Button>
    </div>
    <div class="grid grid-cols-7 border-b-2 border-foreground pb-1 text-sm font-bold" aria-hidden="true">
      {#each days.slice(0, 7) as d (d)}<span class="px-1.5">{format(d, { weekday: 'short' })}</span>{/each}
    </div>
    <div class="grid grid-cols-7">
      {#each days as d (d)}
        {const held = $derived(byDay.get(d) ?? [])}
        {const late = $derived(held.some((i) => isLate(data, i)))}
        <div
          role="group"
          aria-label={full(d)}
          class={['relative min-h-14 border-b border-border p-1 sm:min-h-29', picked === d && 'bg-border', over === d && 'bg-border outline-2 -outline-offset-2 outline-foreground']}
          ondragover={(e) => drag && (e.preventDefault(), (over = d))}
          ondrop={(e) => drop(e, d)}
        >
          <button class="absolute inset-0 hover:bg-border/50" aria-pressed={picked === d} aria-label={t('{0}: {1} tugas', full(d), held.length)} onclick={() => pick(d)}></button>
          <span class="pointer-events-none relative flex items-center justify-between gap-1">
            <span class={['grid size-6 place-items-center text-sm tabular-nums', d === today() ? 'rounded-md bg-primary font-bold text-primary-foreground' : d.startsWith(month) ? 'font-medium' : 'text-muted-foreground']}>{Number(d.slice(8))}</span>
          </span>
          {#if held.length}<span class={['pointer-events-none relative block pl-1.5 text-sm font-bold tabular-nums sm:hidden', late && 'text-destructive']} aria-hidden="true">{held.length}{late ? '!' : ''}</span>{/if}
          <div class="pointer-events-none relative mt-1 hidden space-y-0.5 sm:block">
            {#each held.slice(0, held.length > CHIPS ? CHIPS - 1 : CHIPS) as i (i.id)}
              <a
                {...source(i)}
                href={`${base}/${i.number}`}
                title={i.title}
                class={['pointer-events-auto block truncate rounded-sm bg-card px-1.5 text-xs leading-6 hover:underline', isClosed(data, i) ? 'text-muted-foreground line-through' : isLate(data, i) && 'font-semibold text-destructive', drag === i.id && 'opacity-50']}>{i.title}</a
              >
            {/each}
            {#if held.length > CHIPS}<span class="block px-1.5 text-xs leading-6">{t('{0} lagi', held.length - CHIPS + 1)}</span>{/if}
          </div>
        </div>
      {/each}
    </div>
  </section>

  <section class="mt-6 lg:sticky lg:top-0 lg:mt-0" aria-label={t('Tugas pada hari yang dipilih')}>
    <h2 class="flex min-h-11 items-center border-b-2 border-foreground">{picked ? full(picked) : t('Tanpa tenggat')}</h2>
    {#if picked === '' && list.length && canEdit}<p class="hint hidden pt-2 pointer-fine:block">{t('Seret tugas ke kalender untuk memberi tenggat.')}</p>{/if}
    {#each list.slice(0, limit) as i (i.id)}
      <div class="flex min-h-12 items-center gap-2 border-b border-border">
        <PriorityMark value={i.priority} />
        <a {...source(i)} class={['min-w-0 flex-1 content-center self-stretch py-2 text-sm break-words hover:underline', isClosed(data, i) && 'text-muted-foreground line-through']} href={`${base}/${i.number}`}>{i.title}</a>
        <Meta {data} issue={i} />
      </div>
    {:else}
      <p class="hint py-3">{picked ? t('Tidak ada tugas yang jatuh tempo pada tanggal ini.') : t('Semua tugas sudah punya tenggat.')}</p>
    {/each}
    {#if list.length > limit}<Button variant="outline" class="mt-2 w-full" onclick={() => (limit += PAGE)}>{t('Tampilkan lagi ({0})', list.length - limit)}</Button>{/if}
  </section>
</div>
