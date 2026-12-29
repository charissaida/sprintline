import { SvelteMap } from 'svelte/reactivity'
import { locale } from './i18n.svelte'
import { checkInbox } from './inbox.svelte'
import { session } from './state.svelte'
import { api, ApiError, message, newID, read, type Issue, type IssueDetail, type ProjectDetail } from './api'

type Op = { id: string; changes: Partial<Issue> }

/**
 * Data satu proyek yang sedang dibuka. Tampilan = data server + perubahan yang belum
 * dikonfirmasi, sehingga perubahan terasa langsung dan batal sendiri jika ditolak.
 */
export class ProjectData {
  detail = $state<ProjectDetail | null>(null)
  issues = new SvelteMap<string, Issue>()
  loaded = $state(false)
  failed = $state('')
  error = $state('')
  /** Naik setiap kali komentar atau lampiran sebuah tugas berubah. Kunci kosong berarti semuanya. */
  changes = new SvelteMap<string, number>()

  /** Naik setiap kali ada halaman yang berubah. */
  pagesChanged = $state(0)

  #server = new Map<string, Issue>()
  #ops: Op[] = []
  #queue = new Map<string, Promise<boolean>>()
  #deleted = new Set<string>()
  #touched = new Set<string>()
  #loading = false
  #again = false
  #source?: EventSource
  #timer?: ReturnType<typeof setTimeout>
  #closed = false

  constructor(public id: string) {
    this.#connect()
  }

  get path() {
    return '/projects/' + this.id
  }

  close() {
    this.#closed = true
    this.#source?.close()
    clearTimeout(this.#timer)
  }

  #connect() {
    const es = (this.#source = new EventSource('/api' + this.path + '/events'))
    // "ready" juga datang setelah tersambung ulang; kejadian yang terlewat ditutup dengan memuat ulang.
    es.addEventListener('ready', () => (this.load(), this.#bump(''), this.pagesChanged++))
    es.addEventListener('timeline', (e) => this.#bump(JSON.parse(e.data).id))
    es.addEventListener('pages', () => this.pagesChanged++)
    es.addEventListener('notify', checkInbox)
    es.addEventListener('reload', () => this.load())
    es.addEventListener('project', () => this.loadDetail().catch(() => {}))
    es.addEventListener('issue', (e) => this.#accept(JSON.parse(e.data)))
    es.addEventListener('deleted', (e) => this.#remove(JSON.parse(e.data).id))
    es.onerror = () => {
      if (!this.loaded) this.load()
      if (es.readyState !== EventSource.CLOSED || this.#closed) return
      this.#timer = setTimeout(() => this.#connect(), 10_000)
    }
  }

  #bump(id: string) {
    this.changes.set(id, (this.changes.get(id) ?? 0) + 1)
  }

  async loadDetail() {
    this.detail = await read<ProjectDetail>(this.path)
  }

  async load() {
    if (this.#loading) {
      this.#again = true
      return
    }
    this.#loading = true
    this.#touched.clear()
    try {
      await this.loadDetail()
      const seen = new Set<string>()
      for (let after = 0, more = true; more; ) {
        const page = await read<{ issues: Issue[]; more: boolean }>(`${this.path}/issues?after=${after}`)
        for (const i of page.issues) {
          seen.add(i.id)
          after = i.number
          this.#accept(i, false)
        }
        more = page.more
      }
      for (const id of [...this.#server.keys()]) if (!seen.has(id) && !this.#touched.has(id)) this.#remove(id, false)
      this.loaded = true
      this.failed = ''
    } catch (e) {
      const lost = e instanceof ApiError && [401, 404].includes(e.status)
      if (!this.loaded || lost) this.failed = message(e)
      if (lost) this.close()
    }
    this.#loading = false
    if (this.#again && !this.#closed) {
      this.#again = false
      this.load()
    }
  }

  #accept(i: Issue, live = true) {
    if (live) this.#touched.add(i.id)
    if (this.#deleted.has(i.id)) return
    const cur = this.#server.get(i.id)
    if (cur && cur.version >= i.version) return
    this.#server.set(i.id, i)
    this.#render(i.id)
  }

  #remove(id: string, forever = true) {
    if (forever) this.#deleted.add(id)
    this.#server.delete(id)
    this.issues.delete(id)
    for (const c of this.#server.values()) {
      if (c.parent_id !== id) continue
      this.#server.set(c.id, { ...c, parent_id: null })
      this.#render(c.id)
    }
  }

  #render(id: string) {
    const base = this.#server.get(id)
    if (base) this.issues.set(id, Object.assign({}, base, ...this.#ops.filter((o) => o.id === id).map((o) => o.changes)))
  }

  /** Perubahan pada tugas yang sama dikirim bergiliran, agar versinya selalu tepat. */
  #change(id: string, changes: Partial<Issue>, send: (version: number) => Promise<Issue[]>): Promise<boolean> {
    const op = { id, changes }
    this.#ops.push(op)
    this.#render(id)
    this.error = ''
    const done = (this.#queue.get(id) ?? Promise.resolve(true)).then(async () => {
      let ok = true
      try {
        for (const i of await send(this.#server.get(id)?.version ?? 0)) this.#accept(i)
      } catch (e) {
        ok = false
        this.error = message(e)
        if (e instanceof ApiError && e.status === 409) await this.fetch(this.#server.get(id)?.number ?? 0).catch(() => {})
      }
      this.#ops.splice(this.#ops.indexOf(op), 1)
      this.#render(id)
      return ok
    })
    this.#queue.set(id, done)
    return done
  }

  edit(id: string, changes: Partial<IssueDetail>) {
    const shown = { ...changes }
    delete shown.description
    if (changes.state_id) shown.sort_order = this.#end(changes.state_id)
    return this.#change(id, shown, async (version) => [await api<Issue>('PATCH', `${this.path}/issues/${id}`, { ...changes, version })])
  }

  move(id: string, state_id: string, before?: Issue) {
    let sort_order = this.#end(state_id)
    if (before) {
      let prev = -Infinity
      for (const i of this.issues.values())
        if (i.state_id === state_id && i.id !== id && i.sort_order < before.sort_order) prev = Math.max(prev, i.sort_order)
      sort_order = prev === -Infinity ? before.sort_order - 1024 : (prev + before.sort_order) / 2
    }
    return this.#change(id, { state_id, sort_order }, () =>
      api<Issue[]>('POST', `${this.path}/issues/${id}/move`, { state_id, before_id: before?.id ?? '' }),
    )
  }

  #end(state: string) {
    let max = 0
    for (const i of this.issues.values()) if (i.state_id === state) max = Math.max(max, i.sort_order)
    return max + 1024
  }

  async create(fields: Partial<IssueDetail>, id = newID()) {
    const i = await api<IssueDetail>('POST', `${this.path}/issues`, { ...fields, id })
    this.#accept(i)
    return i
  }

  async fetch(number: number) {
    const i = await read<IssueDetail>(`${this.path}/issues/${number}`)
    this.#accept(i)
    return i
  }

  async delete(id: string) {
    await api('DELETE', `${this.path}/issues/${id}`)
    this.#remove(id)
  }
}

/** Orang yang dapat disebut: semua yang dapat membuka proyek, kecuali diri sendiri. */
export const mentionable = (data: ProjectData) => data.detail!.people.filter((p) => p.user_id !== session.user?.id).map((p) => ({ id: p.user_id, name: p.name }))

export const byOrder = (a: Issue, b: Issue) => a.sort_order - b.sort_order || (a.id < b.id ? -1 : 1)

const short = $derived(new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'short', timeZone: 'UTC' }))
const long = $derived(new Intl.DateTimeFormat(locale(), { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' }))
export function showDate(d: string) {
  return (d.slice(0, 4) === String(new Date().getFullYear()) ? short : long).format(new Date(d + 'T00:00:00Z'))
}

export const initials = (n: string) => n.split(/\s+/).slice(0, 2).map((w) => [...w][0]).join('').toUpperCase()

/** Tanggal menurut zona waktu perangkat. */
export const dayOf = (d: Date) => new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 10)
export const today = () => dayOf(new Date())

const DAY = 86_400_000
export const addDays = (day: string, n: number) => new Date(Date.parse(day) + n * DAY).toISOString().slice(0, 10)
export const daysBetween = (a: string, b: string) => (Date.parse(b) - Date.parse(a)) / DAY
/** Senin pada minggu yang sama. */
export const monday = (day: string) => addDays(day, -((new Date(day).getUTCDay() + 6) % 7))
/** Jadwal digeser utuh, sehingga lamanya tetap. */
export const shifted = (i: Issue, n: number): Partial<Issue> => ({ ...(i.start_date && { start_date: addDays(i.start_date, n) }), ...(i.due_date && { due_date: addDays(i.due_date, n) }) })

export const isClosed = (data: ProjectData, i: Issue) => ['completed', 'cancelled'].includes(data.detail!.states.find((s) => s.id === i.state_id)?.group ?? '')
export const isLate = (data: ProjectData, i: Issue) => !!i.due_date && i.due_date < today() && !isClosed(data, i)

/** Mengganti isi kolom beserta nilai yang dipegang komponen Input. */
export function setField(el: HTMLInputElement, value: string) {
  el.value = value
  el.dispatchEvent(new Event('input', { bubbles: true }))
}
