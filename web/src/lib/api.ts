import type { ViewSettings } from './filter'
import { lang, t, type Key } from './i18n.svelte'
import { cache, net } from './offline.svelte'

export type Role = 'admin' | 'member' | 'guest'
export type User = { id: string; name: string; email: string; email_off: boolean }
export type Workspace = { id: string; name: string; slug: string; role: Role }
export type Member = { user_id: string; name: string; email: string; role: Role }
export type Invitation = { id: string; email: string; role: Role; max_uses: number; use_count: number; expires_at: number }

export type Project = {
  id: string
  workspace_id: string
  name: string
  identifier: string
  description: string
  network_type: 'public' | 'private'
  role: Role
}
export type Group = 'backlog' | 'unstarted' | 'started' | 'completed' | 'cancelled'
export type State = { id: string; name: string; color: string; group: Group; sequence: number }
export type Label = { id: string; name: string; color: string }
export type Person = { user_id: string; name: string; role: Role; explicit: boolean }
export type Cycle = { id: string; name: string; start_date: string; end_date: string }
export type Module = { id: string; name: string; lead_id: string | null; target_date: string | null; members: string[] }
export type Layout = 'list' | 'board' | 'table' | 'calendar' | 'gantt'
export type SavedView = { id: string; name: string; layout: Layout; filters: ViewSettings; access: 'public' | 'private'; created_by: string | null }
export type PageInfo = { id: string; name: string; locked: boolean; access: 'public' | 'private'; version: number; created_by: string | null; creator: string; updated_at: number }
export type Page = PageInfo & { body: string }
export type ProjectDetail = { project: Project; states: State[]; labels: Label[]; people: Person[]; cycles: Cycle[]; modules: Module[]; views: SavedView[] }
export type Priority = 'urgent' | 'high' | 'medium' | 'low' | 'none'
export type Issue = {
  id: string
  number: number
  title: string
  state_id: string
  priority: Priority
  estimate: number | null
  sort_order: number
  parent_id: string | null
  start_date: string | null
  due_date: string | null
  cycle_id: string | null
  module_id: string | null
  completed_at: number | null
  assignees: string[]
  labels: string[]
  version: number
  created_by: string | null
  created_at: number
  updated_at: number
}
export type IssueDetail = Issue & { description: string }

export type Comment = { id: string; author_id: string | null; author: string; body: string; version: number; created_at: number }
export type Activity = { id: string; actor: string; verb: string; old: string; new: string; created_at: number }
/** Aktivitas di seluruh proyek, termasuk tugas baru dan komentar. */
export type ProjectActivity = Activity & { number: number; title: string }
export type Attachment = { id: string; uploaded_by: string | null; name: string; type: string; size: number }
export type Timeline = { creator: string; comments: Comment[]; activities: Activity[]; more: boolean; attachments: Attachment[] }

export const priorityNames: Record<Priority, Key> = { urgent: 'Mendesak', high: 'Tinggi', medium: 'Sedang', low: 'Rendah', none: 'Tanpa prioritas' }
export const groupNames: Record<Group, Key> = {
  backlog: 'Backlog',
  unstarted: 'Belum mulai',
  started: 'Berjalan',
  completed: 'Selesai',
  cancelled: 'Dibatalkan',
}

export const roleNames: Record<Role, Key> = { admin: 'Admin', member: 'Anggota', guest: 'Tamu' }

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message)
  }
}

export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  const file = body instanceof Blob
  try {
    res = await fetch('/api' + path, {
      method,
      // Server memakai bahasa ini untuk pesan kesalahan, email, dan status proyek baru.
      headers: { 'Accept-Language': lang.value, ...(body !== undefined && { 'Content-Type': file ? 'application/octet-stream' : 'application/json' }) },
      body: body === undefined ? undefined : file ? body : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, t('Tidak dapat terhubung ke server. Periksa koneksi Anda.'))
  }
  if (res.status === 401 && !path.startsWith('/auth/')) await cache.clear()
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => null)
  if (!res.ok || data === null) throw new ApiError(res.status, data?.error ?? t('Server sedang bermasalah. Coba lagi.'))
  return data as T
}

/** Mengunduh berkas buatan server, dengan bahasa yang sedang dipakai. */
export async function download(path: string) {
  const res = await fetch('/api' + path, { headers: { 'Accept-Language': lang.value } }).catch(() => null)
  if (!res) throw new ApiError(0, t('Tidak dapat terhubung ke server. Periksa koneksi Anda.'))
  if (!res.ok) throw new ApiError(res.status, (await res.json().catch(() => null))?.error ?? t('Server sedang bermasalah. Coba lagi.'))
  const a = document.createElement('a')
  a.href = URL.createObjectURL(await res.blob()) // gagal jika sambungan terputus di tengah berkas
  a.download = res.headers.get('Content-Disposition')?.match(/filename="([^"]+)"/)?.[1] ?? 'sprintline'
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 60_000)
}

/** Membaca data dari server, atau salinan terakhirnya jika server tidak terjangkau. */
export async function read<T>(path: string): Promise<T> {
  const at = cache.epoch()
  try {
    const data = await api<T>('GET', path)
    net.offline = false
    cache.put(path, data, at)
    return data
  } catch (e) {
    if (e instanceof ApiError && [0, 502, 503, 504].includes(e.status)) {
      const saved = await cache.get<T>(path)
      if (saved !== undefined) {
        net.offline = true
        return saved
      }
    }
    throw e
  }
}

export const message = (e: unknown) => (e instanceof Error ? e.message : t('Terjadi kesalahan.'))

/** UUIDv7 dari klien membuat pengiriman ulang tidak menghasilkan data ganda. */
export function newID(): string {
  const b = crypto.getRandomValues(new Uint8Array(16))
  let t = Date.now()
  for (let i = 5; i >= 0; i--) {
    b[i] = t % 256
    t = Math.floor(t / 256)
  }
  b[6] = (b[6] & 0x0f) | 0x70
  b[8] = (b[8] & 0x3f) | 0x80
  const h = Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`
}
