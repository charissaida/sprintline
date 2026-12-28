<script lang="ts">
  import type { Cycle, Issue } from '../lib/api'
  import { locale, t } from '../lib/i18n.svelte'
  import { dayOf, showDate, today, type ProjectData } from '../lib/project.svelte'

  // shortcut: tugas yang masuk di tengah sprint dihitung sejak hari pertama, catat tanggal masuknya jika penambahan perlu terlihat.
  let { data, cycle, issues }: { data: ProjectData; cycle: Cycle; issues: Issue[] } = $props()
  const H = 180
  const DAY = 86_400_000
  let width = $state(0)
  let hover = $state<number | null>(null)

  const chart = $derived.by(() => {
    const cancelled = new Set(data.detail!.states.filter((s) => s.group === 'cancelled').map((s) => s.id))
    const done = issues.filter((i) => !cancelled.has(i.state_id)).map((i) => (i.completed_at ? dayOf(new Date(i.completed_at)) : '9999'))
    const first = Date.parse(cycle.start_date)
    const days = Array.from({ length: (Date.parse(cycle.end_date) - first) / DAY + 1 }, (_, i) => new Date(first + i * DAY).toISOString().slice(0, 10))
    const start = done.filter((d) => d >= cycle.start_date).length
    const now = today()
    // Titik ke-0 adalah awal hari pertama. Titik berikutnya adalah akhir tiap hari.
    const points = [{ day: '', left: start as number | null, even: start }]
    for (const [i, day] of days.entries())
      points.push({ day, left: day <= now ? done.filter((d) => d > day).length : null, even: start * (1 - (i + 1) / days.length) })
    return { total: done.length, start, points, last: points.filter((p) => p.left !== null).length - 1 }
  })
  const step = $derived([1, 2, 5, 10, 20, 50, 100, 200, 500, 1000, 5000, 20000].find((s) => chart.start / s <= 4) ?? chart.start)
  const max = $derived(Math.max(step, Math.ceil(chart.start / step) * step))
  const ticks = $derived(Array.from({ length: max / step + 1 }, (_, i) => i * step))
  const x = (i: number) => 32 + (i / (chart.points.length - 1)) * Math.max(0, width - 44)
  const y = (n: number) => 10 + (1 - n / max) * (H - 38)
  const line = $derived(chart.points.slice(0, chart.last + 1).map((p, i) => `${x(i)},${y(p.left!)}`).join(' '))
  const number = $derived(new Intl.NumberFormat(locale(), { maximumFractionDigits: 1 }))
  const now = $derived(chart.points[chart.last])
  const text = $derived.by(() => {
    const p = hover === null ? null : chart.points[hover]
    if (p) {
      const when = p.day ? showDate(p.day) : t('Awal sprint')
      return p.left === null ? t('{0}: laju merata {1}', when, number.format(p.even)) : t('{0}: sisa {1} tugas, laju merata {2}', when, p.left, number.format(p.even))
    }
    if (!now.left) return t('Semua tugas selesai.')
    if (cycle.end_date < today()) return t('Sisa {0} tugas saat sprint berakhir.', now.left)
    return t('Sisa {0} tugas. Dengan laju merata, sisanya {1} di akhir hari ini.', now.left, number.format(now.even))
  })

  function move(e: PointerEvent) {
    const at = ((e.clientX - (e.currentTarget as Element).getBoundingClientRect().left - 32) / Math.max(1, width - 44)) * (chart.points.length - 1)
    hover = Math.min(chart.points.length - 1, Math.max(0, Math.round(at)))
  }
</script>

{#if chart.total}
  <figure class="mt-4">
    <figcaption class="flex flex-wrap items-baseline justify-between gap-x-6 gap-y-1">
      <span class="text-sm font-medium">{t('Sisa tugas per hari')}</span>
      <span class="hint flex gap-4" aria-hidden="true">
        <span class="flex items-center gap-1.5"><svg width="18" height="4"><line x2="18" y1="2" y2="2" class="stroke-foreground" stroke-width="2" /></svg>{t('Sisa')}</span>
        <span class="flex items-center gap-1.5"><svg width="18" height="4"><line x2="18" y1="2" y2="2" class="stroke-muted-foreground" stroke-width="1.5" stroke-dasharray="6 4" /></svg>{t('Laju merata')}</span>
      </span>
    </figcaption>
    <p class="hint mt-1 min-h-10 sm:min-h-5">{text}</p>
    <div class="mt-1" bind:clientWidth={width}>
      <svg {width} height={H} role="img" aria-label={text} class="block touch-pan-y" onpointermove={move} onpointerdown={move} onpointerleave={() => (hover = null)}>
        {#each ticks as n (n)}
          <line x1="32" x2={width - 12} y1={y(n)} y2={y(n)} class="stroke-border" />
          <text x="24" y={y(n) + 4} text-anchor="end" class="fill-muted-foreground text-xs tabular-nums">{n}</text>
        {/each}
        <text x="32" y={H - 6} class="fill-muted-foreground text-xs">{showDate(cycle.start_date)}</text>
        <text x={width - 12} y={H - 6} text-anchor="end" class="fill-muted-foreground text-xs">{showDate(cycle.end_date)}</text>
        {#if hover !== null}<line x1={x(hover)} x2={x(hover)} y1="10" y2={H - 28} class="stroke-input" />{/if}
        <line x1={x(0)} y1={y(chart.start)} x2={x(chart.points.length - 1)} y2={y(0)} class="stroke-muted-foreground" stroke-width="1.5" stroke-dasharray="6 4" />
        <polyline points={line} fill="none" class="stroke-foreground" stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
        <circle cx={x(chart.last)} cy={y(now.left ?? 0)} r="5" class={['stroke-background', cycle.end_date < today() ? 'fill-foreground' : 'fill-mark']} stroke-width="2" />
      </svg>
    </div>
    <details class="text-sm">
      <summary class="text-action inline-flex w-fit items-center px-0!">{t('Lihat angkanya')}</summary>
      <table class="w-full max-w-sm text-left tabular-nums">
        <thead><tr class="border-b border-foreground"><th class="py-1">{t('Akhir hari')}</th><th class="py-1 text-right">{t('Sisa')}</th><th class="py-1 text-right">{t('Laju merata')}</th></tr></thead>
        <tbody>
          {#each chart.points.slice(1) as p (p.day)}<tr class="border-b border-border"><td class="py-1">{showDate(p.day)}</td><td class="text-right">{p.left ?? ''}</td><td class="text-right">{number.format(p.even)}</td></tr>{/each}
        </tbody>
      </table>
    </details>
  </figure>
{/if}
