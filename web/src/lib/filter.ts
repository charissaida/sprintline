import { priorityNames, type Issue, type Priority } from './api'
import { t, type Key } from './i18n.svelte'
import { dayOf, today, type ProjectData } from './project.svelte'
import { session } from './state.svelte'

// Bentuk ini diperiksa server, lihat viewFilters di internal/api/pages.go.
export const fieldNames = { state: 'Status', priority: 'Prioritas', assignee: 'Penanggung jawab', due: 'Tenggat', label: 'Label', cycle: 'Sprint', module: 'Modul', creator: 'Pembuat' } satisfies Record<string, Key>
export type Field = keyof typeof fieldNames
export const fields = Object.keys(fieldNames) as Field[]
export type Filters = Partial<Record<Field, string[]>> & { query?: string }

export const groupings = { state: 'Status', priority: 'Prioritas', assignee: 'Penanggung jawab', cycle: 'Sprint', module: 'Modul' } satisfies Record<string, Key>
export type GroupBy = keyof typeof groupings
export type SortBy = 'number' | 'title' | 'state' | 'priority' | 'start_date' | 'due_date' | 'estimate' | 'cycle' | 'module'
export type ViewSettings = Filters & { group?: GroupBy; sort?: SortBy; down?: boolean }

type Option = { id: string; name: string }
export type Options = Record<Field, Option[]>

/** Pilihan tiap saringan. Yang sudah dihapus dari proyek tidak ada di sini, sehingga diabaikan. */
export function filterOptions(data: ProjectData): Options {
  const { states, labels, cycles, modules, people } = data.detail!
  const me = { id: 'me', name: t('Saya') }
  const persons = people.map((p) => ({ id: p.user_id, name: p.name }))
  const none = (name: Key) => ({ id: 'none', name: t(name) })
  return {
    state: states,
    priority: (Object.keys(priorityNames) as Priority[]).map((id) => ({ id, name: t(priorityNames[id]) })),
    assignee: [me, none('Belum ditugaskan'), ...persons],
    due: [{ id: 'late', name: t('Lewat tenggat') }, { id: 'week', name: t('Dalam 7 hari') }, none('Tanpa tenggat')],
    label: labels.length ? [...labels, none('Tanpa label')] : [],
    cycle: cycles.length ? [{ id: 'active', name: t('Sprint yang berjalan') }, ...cycles, none('Tanpa sprint')] : [],
    module: modules.length ? [...modules, none('Tanpa modul')] : [],
    creator: [me, ...persons],
  }
}

/** Pilihan yang masih berlaku dari satu saringan. */
export const chosen = (options: Options, filters: Filters, f: Field) => options[f].filter((o) => filters[f]?.includes(o.id))

/** Di dalam satu saringan cukup salah satu yang cocok, antarsaringan semuanya harus cocok. */
export function matcher(data: ProjectData, options: Options, filters: Filters): (i: Issue) => boolean {
  const { states, cycles, project } = data.detail!
  const me = session.user?.id
  const now = today()
  const week = dayOf(new Date(Date.now() + 6 * 86_400_000))
  const closed = new Set(states.filter((s) => s.group === 'completed' || s.group === 'cancelled').map((s) => s.id))
  const running = new Set(cycles.filter((c) => c.start_date <= now && now <= c.end_date).map((c) => c.id))
  const orNone = (list: string[]) => (list.length ? list : ['none'])
  const withMe = (list: string[]) => (me && list.includes(me) ? [...list, 'me'] : list)
  const keys: Record<Field, (i: Issue) => string[]> = {
    state: (i) => [i.state_id],
    priority: (i) => [i.priority],
    assignee: (i) => orNone(withMe(i.assignees)),
    label: (i) => orNone(i.labels),
    cycle: (i) => (i.cycle_id ? [i.cycle_id, running.has(i.cycle_id) ? 'active' : ''] : ['none']),
    module: (i) => [i.module_id ?? 'none'],
    creator: (i) => (i.created_by ? withMe([i.created_by]) : []),
    due: (i) => (!i.due_date ? ['none'] : closed.has(i.state_id) ? [] : i.due_date < now ? ['late'] : i.due_date <= week ? ['week'] : []),
  }
  const tests = fields.flatMap((f) => {
    const ids = new Set(chosen(options, filters, f).map((o) => o.id))
    return ids.size ? [(i: Issue) => keys[f](i).some((k) => ids.has(k))] : []
  })
  const q = filters.query?.trim().toLowerCase()
  const code = project.identifier.toLowerCase() + '-'
  if (q) tests.push((i) => i.title.toLowerCase().includes(q) || (code + i.number).includes(q))
  return (i) => tests.every((test) => test(i))
}

/** Tugas dalam kelompok yang tidak kosong, menurut urutan di proyek. */
export function grouped(data: ProjectData, issues: Issue[], by: GroupBy): (Option & { list: Issue[] })[] {
  const { states, cycles, modules, people } = data.detail!
  const groups: Record<GroupBy, () => Option[]> = {
    state: () => states,
    priority: () => (Object.keys(priorityNames) as Priority[]).map((id) => ({ id, name: t(priorityNames[id]) })),
    cycle: () => [...cycles, { id: '', name: t('Tanpa sprint') }],
    module: () => [...modules, { id: '', name: t('Tanpa modul') }],
    assignee: () => [...people.map((p) => ({ id: p.user_id, name: p.name })), { id: '', name: t('Belum ditugaskan') }],
  }
  const keys: Record<GroupBy, (i: Issue) => (string | null)[]> = { state: (i) => [i.state_id], priority: (i) => [i.priority], cycle: (i) => [i.cycle_id], module: (i) => [i.module_id], assignee: (i) => i.assignees }
  const out = new Map(groups[by]().map(({ id, name }) => [id, { id, name, list: [] as Issue[] }]))
  for (const i of issues) {
    const held = keys[by](i).filter((k) => k && out.has(k))
    for (const k of held.length ? held : ['']) out.get(k!)?.list.push(i)
  }
  return [...out.values()].filter((g) => g.list.length)
}

/** Bentuk tetap untuk disimpan dan dibandingkan. */
export function tidy(v: ViewSettings): ViewSettings {
  const out: ViewSettings = { group: v.group || 'state', sort: v.sort || 'number', down: !!v.down }
  if (v.query?.trim()) out.query = v.query.trim()
  for (const f of fields) if (v[f]?.length) out[f] = [...v[f]].sort()
  return out
}
export const sameView = (a: ViewSettings, b: ViewSettings) => JSON.stringify(tidy(a)) === JSON.stringify(tidy(b))
