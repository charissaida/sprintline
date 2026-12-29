<script lang="ts">
  import { Button, buttonVariants } from '$lib/components/ui/button'
  import { NativeSelect } from '$lib/components/ui/native-select'
  import { cn } from '$lib/utils'
  import { api, message, newID, priorityNames, read, type Issue, type IssueDetail, type Member, type Priority } from '../lib/api'
  import { dateOrder, decode, guessColumns, guessGroup, guessPriority, parseCSV, parseDate, plainKey, toHTML } from '../lib/csv'
  import { t, type Key } from '../lib/i18n.svelte'
  import { showDate, type ProjectData } from '../lib/project.svelte'

  let { data, base }: { data: ProjectData; base: string } = $props()
  const MAX_ROWS = 5000
  const MAX_FILE = 10 * 1024 * 1024
  const BATCH = 100 // pasangan dari maxImport di internal/api/transfer.go
  const BYTES = 90_000 // server menerima 128 KB per permintaan
  const names = {
    title: 'Judul', description: 'Deskripsi', state: 'Status', priority: 'Prioritas', assignee: 'Penanggung jawab', labels: 'Label',
    start_date: 'Mulai', due_date: 'Tenggat', estimate: 'Poin', cycle: 'Sprint', module: 'Modul',
  } satisfies Record<string, Key>
  type Field = keyof typeof names
  const fields = Object.keys(names) as Field[]

  let file = $state('')
  let error = $state('')
  let head = $state.raw<string[]>([])
  let rows = $state.raw<string[][]>([])
  let column = $state<Record<Field, number>>({} as Record<Field, number>)
  let dayFirst = $state(true)
  let states = $state<Record<string, string>>({}) // pilihan pengguna untuk status yang tidak dikenal
  let members = $state.raw<Member[]>([])
  // svelte-ignore state_referenced_locally
  read<{ members: Member[] }>('/workspaces/' + data.detail!.project.workspace_id).then((r) => (members = r.members), () => {})

  async function choose(input: HTMLInputElement) {
    const f = input.files?.[0]
    input.value = ''
    if (!f) return
    error = ''
    if (f.size > MAX_FILE) return void (error = t('Ukuran berkas maksimal 10 MB.'))
    const all = parseCSV(decode(await f.arrayBuffer()))
    if (all.length < 2) return void (error = t('Berkas ini tidak berisi tugas. Baris pertama harus berisi nama kolom, dan tugas mulai dari baris kedua.'))
    if (all.length - 1 > MAX_ROWS) return void (error = t('Berkas ini berisi {0} baris. Bagi menjadi beberapa berkas berisi paling banyak {1} baris.', all.length - 1, MAX_ROWS))
    file = f.name
    ;[head, ...rows] = all
    column = guessColumns(head) as Record<Field, number>
    states = {}
    dayFirst = order ?? true
    left = []
    sent = 0
  }

  const cell = (r: string[], f: Field) => (column[f] >= 0 ? (r[column[f]] ?? '') : '')
  const order = $derived(dateOrder(rows.flatMap((r) => [cell(r, 'start_date'), cell(r, 'due_date')])))
  const detail = $derived(data.detail!)
  const byName = (list: { id: string; name: string }[]) => new Map(list.map((x) => [plainKey(x.name), x.id]))
  const stateIDs = $derived(byName(detail.states))
  /** Status di berkas yang namanya tidak ada di proyek, beserta tebakannya. */
  const unknown = $derived.by(() => {
    const seen = new Map<string, string>()
    for (const r of rows) {
      const v = cell(r, 'state')
      const key = plainKey(v)
      if (v && !stateIDs.has(key) && !seen.has(key)) seen.set(key, v)
    }
    return [...seen].map(([key, name]) => ({ key, name, guess: detail.states.find((s) => s.group === guessGroup(name))?.id ?? '' }))
  })
  const stateOf = $derived(new Map(unknown.map((u) => [u.key, states[u.key] ?? u.guess])))

  type Draft = { issue: Partial<IssueDetail>; labels: string[] }
  const result = $derived.by(() => {
    const drafts: Draft[] = []
    const notes = new Map<Key, { count: number; samples: Set<string> }>()
    const note = (k: Key, sample = '') => {
      const n = notes.get(k) ?? { count: 0, samples: new Set() }
      n.count++
      if (sample && n.samples.size < 3) n.samples.add(sample)
      notes.set(k, n)
    }
    const cycles = byName(detail.cycles)
    const modules = byName(detail.modules)
    // Nama yang sama dipakai dua orang tidak dapat dipastikan, jadi hanya email yang diterima.
    const people = new Map<string, string>()
    const allowed = new Set(detail.people.map((p) => p.user_id))
    for (const p of detail.people) people.set(plainKey(p.name), people.has(plainKey(p.name)) ? '' : p.user_id)
    for (const m of members) if (allowed.has(m.user_id)) people.set(plainKey(m.email), m.user_id)
    const split = (v: string) => v.split(/[,;|]/).map((x) => x.trim()).filter(Boolean)

    for (const r of rows) {
      const title = cell(r, 'title').replace(/\s+/g, ' ')
      if (!title) {
        note('{0} baris tanpa judul dilewati')
        continue
      }
      const chars = [...title]
      if (chars.length > 250) note('{0} judul dipotong menjadi 250 huruf')
      const issue: Partial<IssueDetail> = { title: chars.slice(0, 250).join('') }

      let text = cell(r, 'description')
      if (text) {
        if (text.length > 20_000) {
          note('{0} deskripsi dipotong karena terlalu panjang')
          text = text.slice(0, 20_000).replace(/[\ud800-\udbff]$/, '')
        }
        issue.description = toHTML(text)
      }
      const state = plainKey(cell(r, 'state'))
      const id = state && (stateIDs.get(state) ?? stateOf.get(state))
      if (id) issue.state_id = id

      const priority = cell(r, 'priority')
      if (priority) {
        const p = guessPriority(priority)
        if (p) issue.priority = p as Priority
        else note('{0} prioritas tidak dikenali', priority)
      }
      const start = cell(r, 'start_date')
      const due = cell(r, 'due_date')
      const from = parseDate(start, dayFirst)
      const to = parseDate(due, dayFirst)
      for (const [raw, day] of [[start, from], [due, to]]) if (raw && !day) note('{0} tanggal tidak dikenali', raw)
      if (to) issue.due_date = to
      if (from && to && from > to) note('{0} tanggal mulai dilepas karena melewati tenggat')
      else if (from) issue.start_date = from

      const points = cell(r, 'estimate')
      if (points) {
        const n = Number(points.replace(',', '.'))
        if (n >= 0 && n <= 999) issue.estimate = Math.round(n)
        else note('{0} poin tidak dikenali', points)
      }
      const who = cell(r, 'assignee')
      if (who) {
        const ids = (people.get(plainKey(who)) ? [who] : split(who)).flatMap((n) => {
          const found = people.get(plainKey(n))
          if (!found) note('{0} penanggung jawab tidak ada di proyek ini', n)
          return found ? [found] : []
        })
        if (ids.length) issue.assignees = [...new Set(ids)].slice(0, 20)
      }
      const cycle = cell(r, 'cycle')
      if (cycles.get(plainKey(cycle))) issue.cycle_id = cycles.get(plainKey(cycle))
      else if (cycle) note('{0} sprint tidak ada di proyek ini', cycle)
      const module = cell(r, 'module')
      if (modules.get(plainKey(module))) issue.module_id = modules.get(plainKey(module))
      else if (module) note('{0} modul tidak ada di proyek ini', module)

      const labels = split(cell(r, 'labels')).filter((l) => [...l].length <= 80)
      drafts.push({ issue, labels: labels.slice(0, 20) })
    }
    const known = byName(detail.labels)
    const fresh = new Map(drafts.flatMap((d) => d.labels.filter((l) => !known.has(plainKey(l))).map((l) => [plainKey(l), l])))
    return { drafts, notes: [...notes], fresh: [...fresh.values()] }
  })
  const labelRoom = $derived(200 - detail.labels.length)

  let busy = $state(false)
  let left = $state.raw<object[][]>([]) // bagian yang belum terkirim, dengan ID tetap agar pengiriman ulang tidak menggandakan tugas
  let sent = $state(0)
  let finished = $state(0)
  const total = $derived(sent + left.reduce((n, b) => n + b.length, 0))

  function batches(list: object[]) {
    const size = (v: object) => new TextEncoder().encode(JSON.stringify(v)).length
    const out: object[][] = []
    let bytes = Infinity
    for (const v of list) {
      const n = size(v)
      if (bytes + n > BYTES || out.at(-1)!.length >= BATCH) {
        out.push([])
        bytes = 0
      }
      out.at(-1)!.push(v)
      bytes += n
    }
    return out
  }

  async function start() {
    busy = true
    error = ''
    try {
      if (!left.length) {
        const { drafts, fresh } = result
        for (const name of fresh) await api('POST', data.path + '/labels', { name, color: '#6b6b68' })
        if (fresh.length) await data.loadDetail()
        const labels = byName(data.detail!.labels)
        left = batches(drafts.map((d) => ({ ...d.issue, id: newID(), labels: [...new Set(d.labels.flatMap((l) => labels.get(plainKey(l)) ?? []))] })))
      }
      while (left.length) {
        await api('POST', data.path + '/import', { issues: left[0] })
        sent += left[0].length
        left = left.slice(1)
      }
      finished = sent
      rows = []
    } catch (e) {
      error = message(e)
    }
    busy = false
  }

  const picture = $derived.by(() => {
    const label = new Map<string, string>([...detail.states, ...detail.cycles, ...detail.modules, ...detail.people.map((p) => ({ id: p.user_id, name: p.name }))].map((x) => [x.id, x.name]))
    const first = detail.states.find((s) => s.group === 'unstarted') ?? detail.states[0]
    const show: Record<Field, (i: Partial<Issue & IssueDetail>, d: Draft) => string> = {
      title: (i) => i.title!,
      description: (_, d) => new DOMParser().parseFromString((d.issue.description ?? '').replace(/<br>|<\/p>/g, ' '), 'text/html').body.textContent!.slice(0, 60),
      state: (i) => label.get(i.state_id ?? first.id) ?? '',
      priority: (i) => (i.priority ? t(priorityNames[i.priority]) : ''),
      assignee: (i) => (i.assignees ?? []).map((a) => label.get(a)).join(', '),
      labels: (_, d) => d.labels.join(', '),
      start_date: (i) => (i.start_date ? showDate(i.start_date) : ''),
      due_date: (i) => (i.due_date ? showDate(i.due_date) : ''),
      estimate: (i) => String(i.estimate ?? ''),
      cycle: (i) => label.get(i.cycle_id ?? '') ?? '',
      module: (i) => label.get(i.module_id ?? '') ?? '',
    }
    const used = fields.filter((f) => column[f] >= 0)
    return { used, rows: result.drafts.slice(0, 5).map((d) => used.map((f) => show[f](d.issue, d))) }
  })
  const sample = (f: Field) => (column[f] < 0 ? '' : (rows.find((r) => r[column[f]])?.[column[f]] ?? '').slice(0, 60))
</script>

<svelte:window onbeforeunload={(e) => busy && e.preventDefault()} />

{#snippet picker(label: string)}
  <label class={cn(buttonVariants({ variant: rows.length ? 'outline' : 'default' }), 'cursor-pointer has-focus-visible:ring-3 has-focus-visible:ring-ring')}>
    {label}<input type="file" accept=".csv,.tsv,.txt,text/csv" class="sr-only" onchange={(e) => choose(e.currentTarget)} />
  </label>
{/snippet}

<div class="min-h-0 flex-1 overflow-y-auto">
  <div class="max-w-4xl space-y-8 px-4 py-6 md:px-6">
    {#if finished}
      <section>
        <h2 class="text-xl">{t('{0} tugas sudah diimpor', finished)}</h2>
        <div class="mt-4 flex flex-wrap gap-2">
          <a class={cn(buttonVariants())} href={base + '/list'}>{t('Lihat tugas')}</a>
          <Button variant="outline" onclick={() => ((finished = 0), (file = ''))}>{t('Impor berkas lain')}</Button>
        </div>
      </section>
    {:else if !rows.length}
      <section>
        <h2 class="text-xl">{t('Impor tugas dari CSV')}</h2>
        <p class="mt-2 max-w-prose text-sm">{t('Simpan data dari Excel, Trello, Jira, atau aplikasi lain sebagai CSV, dengan nama kolom di baris pertama. Anda bisa memeriksa hasilnya sebelum disimpan.')}</p>
        <div class="mt-4">{@render picker(t('Pilih berkas CSV'))}</div>
        <p class="hint mt-2">{t('Maksimal {0} tugas dan 10 MB per berkas.', MAX_ROWS)}</p>
        {#if error}<p role="alert" class="mt-3 text-sm font-medium text-destructive">{error}</p>{/if}
      </section>
    {:else}
      <fieldset disabled={busy || !!left.length} class="min-w-0 space-y-8">
        <section>
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="min-w-0"><h2 class="text-xl">{t('Cocokkan kolom')}</h2><p class="hint truncate">{file}</p></div>
            {#if !busy && !left.length}{@render picker(t('Ganti berkas'))}{/if}
          </div>
          <div class="mt-4 grid gap-x-6 gap-y-4 sm:grid-cols-2">
            {#each fields as f (f)}
              <label class="block min-w-0 text-sm font-medium">
                {t(names[f])}{f === 'title' ? ' ' + t('(wajib)') : ''}
                <NativeSelect class="mt-1.5" value={String(column[f])} onValueChange={(v) => (column[f] = Number(v))}>
                  <option value="-1">{t('Tidak diimpor')}</option>
                  {#each head as h, i (i)}<option value={String(i)}>{h || t('Kolom {0}', i + 1)}</option>{/each}
                </NativeSelect>
                {#if sample(f)}<span class="hint mt-1 block truncate font-normal">{t('Contoh: {0}', sample(f))}</span>{/if}
              </label>
            {/each}
          </div>
          {#if order === null}
            <label class="mt-4 block text-sm font-medium sm:max-w-sm">
              {t('Urutan tanggal di berkas')}
              <NativeSelect class="mt-1.5" value={dayFirst ? 'd' : 'm'} onValueChange={(v) => (dayFirst = v === 'd')}><option value="d">{t('Hari/bulan/tahun')}</option><option value="m">{t('Bulan/hari/tahun')}</option></NativeSelect>
            </label>
          {/if}
        </section>

        {#if unknown.length}
          <section>
            <h2>{t('Cocokkan status')}</h2>
            {#if unknown.length > 30}
              <p class="mt-2 text-sm">{t('Kolom ini berisi {0} nilai berbeda, sepertinya bukan status. Pilih kolom lain, atau semuanya memakai status awal.', unknown.length)}</p>
            {:else}
              <div class="rows mt-3">
                {#each unknown as u (u.key)}
                  <label class="flex items-center gap-3 py-2 text-sm"><span class="min-w-0 flex-1 font-medium break-words">{u.name}</span>
                    <NativeSelect class="w-44 sm:w-60" value={stateOf.get(u.key)} onValueChange={(v) => (states[u.key] = v)}>
                      <option value="">{t('Status awal')}</option>
                      {#each detail.states as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
                    </NativeSelect>
                  </label>
                {/each}
              </div>
            {/if}
          </section>
        {/if}
      </fieldset>

      <section>
        <h2>{t('Pratinjau')}</h2>
        {#if column.title < 0}
          <p class="mt-2 text-sm">{t('Pilih dulu kolom yang berisi judul tugas.')}</p>
        {:else}
          <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
          <div class="mt-3 overflow-x-auto" role="region" aria-label={t('Pratinjau')} tabindex="0">
            <table class="w-full text-left text-sm">
              <thead><tr class="border-b-2 border-foreground">{#each picture.used as f (f)}<th class="py-2 pr-4 whitespace-nowrap">{t(names[f])}</th>{/each}</tr></thead>
              <tbody>{#each picture.rows as r, i (i)}<tr class="border-b border-border">{#each r as v, k (k)}<td class="max-w-64 truncate py-2 pr-4">{v}</td>{/each}</tr>{/each}</tbody>
            </table>
          </div>
          {#if result.drafts.length > 5}<p class="hint mt-2">{t('dan {0} tugas lagi', result.drafts.length - 5)}</p>{/if}
          {#if result.notes.length || result.fresh.length}
            <ul class="mt-4 list-disc space-y-1 pl-5 text-sm">
              {#if result.fresh.length}<li>{t('{0} label baru akan dibuat', result.fresh.length)}: {result.fresh.slice(0, 5).join(', ')}{result.fresh.length > 5 ? ', …' : ''}</li>{/if}
              {#each result.notes as [k, n] (k)}<li>{t(k, n.count)}{n.samples.size ? ': ' + [...n.samples].join(', ') + (n.count > n.samples.size ? ', …' : '') : ''}</li>{/each}
            </ul>
          {/if}
        {/if}
      </section>

      <section class="border-t border-border pt-5">
        {#if error}<p role="alert" class="mb-3 text-sm font-medium text-destructive">{error}{sent ? ' ' + t('{0} dari {1} tugas sudah tersimpan. Melanjutkan tidak akan menggandakannya.', sent, total) : ''}</p>{/if}
        {#if result.fresh.length > labelRoom}<p role="alert" class="mb-3 text-sm font-medium text-destructive">{t('Satu proyek maksimal memiliki 200 label. Pilih "Tidak diimpor" untuk kolom label.')}</p>{/if}
        <div class="flex flex-wrap items-center gap-3">
          <Button disabled={busy || !result.drafts.length || (!left.length && result.fresh.length > labelRoom)} onclick={start}>{left.length && !busy ? t('Lanjutkan impor') : t('Impor {0} tugas', left.length || sent ? total : result.drafts.length)}</Button>
          {#if busy}<p class="hint" role="status">{t('{0} dari {1} tersimpan…', sent, total)}</p>{/if}
        </div>
        <p class="hint mt-3">{t('Orang yang ditugaskan tidak dikirimi notifikasi.')}</p>
      </section>
    {/if}
  </div>
</div>
