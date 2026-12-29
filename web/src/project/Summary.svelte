<script lang="ts">
  import { untrack } from 'svelte'
  import { Button } from '$lib/components/ui/button'
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { describe } from '../lib/activity'
  import { message, read, type Issue, type ProjectActivity } from '../lib/api'
  import { filterOptions, grouped, groupings, matcher, type Filters, type GroupBy } from '../lib/filter'
  import { locale, t, type Key } from '../lib/i18n.svelte'
  import { addDays, dayOf, isClosed, monday, showDate, today, type ProjectData } from '../lib/project.svelte'

  let { data, base, show }: { data: ProjectData; base: string; show: (f: Filters) => void } = $props()
  const WEEKS = 8
  const issues = $derived([...data.issues.values()])
  const open = $derived(issues.filter((i) => !isClosed(data, i)))
  const openStates = $derived(data.detail!.states.filter((s) => s.group !== 'completed' && s.group !== 'cancelled').map((s) => s.id))

  // Dihitung dengan saringan yang sama dengan yang dibuka, sehingga angkanya selalu cocok dengan daftarnya.
  const attention = $derived.by(() => {
    const options = filterOptions(data)
    const list: [Key, Filters, boolean][] = [
      ['Lewat tenggat', { due: ['late'] }, true],
      ['Jatuh tempo dalam 7 hari', { due: ['week'] }, false],
      ['Belum ditugaskan', { assignee: ['none'], state: openStates }, false],
      ['Mendesak', { priority: ['urgent'], state: openStates }, false],
    ]
    return list.map(([name, filters, bad]) => ({ name, filters, bad, count: open.filter(matcher(data, options, filters)).length })).filter((a) => a.count)
  })

  let by = $state<GroupBy>('priority')
  const groups = $derived(grouped(data, open, by))
  const longest = $derived(Math.max(1, ...groups.map((g) => g.list.length)))

  const weeks = $derived.by(() => {
    const start = addDays(monday(today()), -7 * (WEEKS - 1))
    const out = Array.from({ length: WEEKS }, (_, i) => ({ from: addDays(start, i * 7), added: 0, done: 0 }))
    const at = new Map(out.map((w) => [w.from, w]))
    const week = (ms: number) => at.get(monday(dayOf(new Date(ms))))
    for (const i of issues) {
      const a = week(i.created_at)
      if (a) a.added++
      const d = i.completed_at && week(i.completed_at)
      if (d) d.done++
    }
    return out
  })
  const tallest = $derived(Math.max(1, ...weeks.flatMap((w) => [w.added, w.done])))
  let hover = $state(WEEKS - 1)
  const range = (from: string) => `${showDate(from)} – ${showDate(addDays(from, 6))}`

  let recent = $state.raw<ProjectActivity[] | null>(null)
  let error = $state('')
  const time = $derived(new Intl.DateTimeFormat(locale(), { dateStyle: 'medium', timeStyle: 'short' }))
  async function load() {
    try {
      recent = await read<ProjectActivity[]>(data.path + '/activity')
      error = ''
    } catch (e) {
      if (!recent) error = message(e)
    }
  }
  // Perubahan beruntun cukup dimuat sekali.
  const latest = $derived([data.issues.size, issues.reduce((n: number, i: Issue) => Math.max(n, i.updated_at), 0), [...data.changes.values()].reduce((a, b) => a + b, 0)].join())
  $effect(() => {
    void latest
    const timer = setTimeout(load, untrack(() => recent || error) ? 1000 : 0)
    return () => clearTimeout(timer)
  })
</script>

{#if !issues.length}
  <p class="hint p-6 text-center">{t('Belum ada tugas.')} {t('Ringkasan terisi setelah ada tugas di proyek ini.')}</p>
{:else}
  <div class="min-h-0 flex-1 overflow-y-auto px-4 pt-5 pb-10 md:px-6 lg:grid lg:grid-cols-[minmax(0,1fr)_minmax(0,24rem)] lg:items-start lg:gap-10">
    <div class="space-y-10">
      <section>
        <h2 class="mb-2">{t('Perlu perhatian')}</h2>
        {#if attention.length}
          <ul class="rows">
            {#each attention as a (a.name)}
              <li><button class="flex min-h-12 w-full items-center gap-4 px-2 text-left hover:bg-card" onclick={() => show(a.filters)}><strong class={['min-w-8 font-display text-2xl font-bold tabular-nums', a.bad && 'text-destructive']}>{a.count}</strong><span class="text-sm font-medium">{t(a.name)}</span></button></li>
            {/each}
          </ul>
        {:else}
          <p class="hint border-t-2 border-foreground py-3">{t('Tidak ada tugas yang lewat tenggat, mendesak, atau belum ditugaskan.')}</p>
        {/if}
      </section>

      <section>
        <div class="flex flex-wrap items-center gap-x-1">
          <h2>{t('{0} tugas terbuka menurut', open.length)}</h2>
          <NativeSelect variant="ghost" class="w-auto text-base font-bold" aria-label={t('Kelompokkan menurut')} bind:value={by}>
            {#each Object.entries(groupings) as [id, name] (id)}<option value={id}>{t(name)}</option>{/each}
          </NativeSelect>
        </div>
        {#if groups.length}
          <ul class="border-t-2 border-foreground pt-1">
            {#each groups as g (g.id)}
              <li>
                <button class="grid min-h-11 w-full grid-cols-[minmax(0,9rem)_1fr] items-center gap-3 rounded-sm px-2 text-left text-sm hover:bg-card" onclick={() => show({ state: openStates, [by]: [g.id || 'none'] })}>
                  <span class="truncate">{g.name}</span>
                  <span class="flex items-center gap-2 pr-8"><span class="h-3 min-w-1 rounded-r-sm bg-foreground" style:width={(g.list.length / longest) * 100 + '%'}></span><strong class="-mr-8 font-semibold tabular-nums">{g.list.length}</strong></span>
                </button>
              </li>
            {/each}
          </ul>
        {:else}
          <p class="hint border-t-2 border-foreground py-3">{t('Semua tugas selesai.')}</p>
        {/if}
      </section>

      <section>
        <figure>
          <figcaption class="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
            <h2>{t('Tugas baru dan selesai per minggu')}</h2>
            <span class="hint flex gap-4" aria-hidden="true">
              <span class="flex items-center gap-1.5"><span class="size-3 rounded-sm bg-input"></span>{t('Baru')}</span>
              <span class="flex items-center gap-1.5"><span class="size-3 rounded-sm bg-foreground"></span>{t('Selesai')}</span>
            </span>
          </figcaption>
          <p class="hint mt-1">{t('{0}: {1} baru, {2} selesai', hover === WEEKS - 1 ? t('Minggu ini') : range(weeks[hover].from), weeks[hover].added, weeks[hover].done)}</p>
          <div class="mt-3 grid grid-cols-8" aria-hidden="true" onpointerleave={() => (hover = WEEKS - 1)}>
            {#each weeks as w, i (w.from)}
              <div role="presentation" onpointerenter={() => (hover = i)} onpointerdown={() => (hover = i)}>
                <div class={['flex h-36 items-end justify-center gap-0.5 border-b-2 border-foreground', hover === i && 'bg-border/60']}>
                  {#each [w.added, w.done] as n, k (k)}<span class={['w-1/3 max-w-6 rounded-t-sm', k ? 'bg-foreground' : 'bg-input']} style:height={(n / tallest) * 92 + '%'}></span>{/each}
                </div>
                <span class={['block pt-1 text-center text-xs text-muted-foreground', i % 2 === 0 && 'max-sm:invisible']}>{showDate(w.from).replace(/ \d{4}$/, '')}</span>
              </div>
            {/each}
          </div>
          <details class="text-sm">
            <summary class="text-action inline-flex w-fit items-center px-0!">{t('Lihat angkanya')}</summary>
            <table class="w-full max-w-sm text-left tabular-nums">
              <thead><tr class="border-b border-foreground"><th class="py-1">{t('Minggu')}</th><th class="py-1 text-right">{t('Baru')}</th><th class="py-1 text-right">{t('Selesai')}</th></tr></thead>
              <tbody>{#each weeks as w (w.from)}<tr class="border-b border-border"><td class="py-1">{range(w.from)}</td><td class="text-right">{w.added}</td><td class="text-right">{w.done}</td></tr>{/each}</tbody>
            </table>
          </details>
        </figure>
      </section>
    </div>

    <section class="mt-10 lg:mt-0">
      <h2 class="mb-2">{t('Aktivitas terbaru')}</h2>
      {#if error}
        <p role="alert" class="text-sm">{error}</p>
        <Button variant="outline" class="mt-3" onclick={load}>{t('Coba lagi')}</Button>
      {:else if !recent}
        <p class="hint" role="status">{t('Memuat…')}</p>
      {:else}
        <ul class="rows">
          {#each recent as a (a.id)}
            <li>
              <a class="block px-2 py-2.5 text-sm hover:bg-card" href={`${base}/${a.number}`}>
                <span class="block font-medium break-words">{data.detail!.project.identifier}-{a.number} {a.title}</span>
                <span class="block break-words text-muted-foreground">{describe(a, data.detail!.project.identifier)}, <time datetime={new Date(a.created_at).toISOString()}>{time.format(a.created_at)}</time></span>
              </a>
            </li>
          {/each}
        </ul>
      {/if}
    </section>
  </div>
{/if}
