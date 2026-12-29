import { api, ApiError, message, read, type Project, type User, type Workspace } from './api'
import { t } from './i18n.svelte'
import { cache } from './offline.svelte'

export const route = $state({ path: location.pathname })

/** Tulisan yang belum disimpan. Selama menyala, setiap perpindahan halaman ditanyakan dulu. */
export const unsaved = { on: false }
function mayLeave() {
  if (unsaved.on && !confirm(t('Tulisan Anda belum disimpan. Tutup tanpa menyimpan?'))) return false
  unsaved.on = false
  return true
}
addEventListener('beforeunload', (e) => unsaved.on && e.preventDefault())

export function go(path: string, replace = false) {
  if (!replace && !mayLeave()) return
  history[replace ? 'replaceState' : 'pushState'](null, '', path)
  route.path = location.pathname
  scrollTo(0, 0)
}

addEventListener('popstate', () => {
  if (mayLeave()) route.path = location.pathname
  else history.pushState(null, '', route.path)
})

/** Menangani klik pada tautan internal tanpa memuat ulang halaman. */
export function onLink(e: MouseEvent) {
  const a = (e.target as Element).closest?.('a')
  if (!a || a.origin !== location.origin || a.target || e.defaultPrevented) return
  if (e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
  e.preventDefault()
  go(a.pathname + a.hash)
}

export const session = $state<{ ready: boolean; user: User | null; workspaces: Workspace[]; pushKey: string; error: string }>({
  ready: false,
  user: null,
  workspaces: [],
  pushKey: '',
  error: '',
})

export async function refresh() {
  session.error = ''
  try {
    const me = await read<{ user: User; workspaces: Workspace[]; push_key: string }>('/me')
    session.user = me.user
    session.workspaces = me.workspaces
    session.pushKey = me.push_key
    if (localStorage.push) import('./push').then((m) => m.syncPush()).catch(() => {}) // dicoba lagi saat aplikasi dibuka berikutnya
  } catch (e) {
    session.user = null
    session.workspaces = []
    if (!(e instanceof ApiError && e.status === 401)) session.error = message(e)
  }
  session.ready = true
}

export const projects = $state<{ byWorkspace: Record<string, Project[]> }>({ byWorkspace: {} })

export async function loadProjects(workspaceID: string) {
  projects.byWorkspace[workspaceID] = await read<Project[]>(`/workspaces/${workspaceID}/projects`)
}

export async function logout() {
  await api('POST', '/auth/logout')
  // Sesi yang berakhir sudah menghentikan push dari server. Ini merapikan sisi browser.
  if (localStorage.push) await import('./push').then((m) => m.disablePush()).catch(() => {})
  // Tema dan bahasa milik perangkat, bukan akun.
  const keep = ['theme', 'lang'].map((k) => [k, localStorage.getItem(k)] as const)
  localStorage.clear()
  for (const [k, v] of keep) if (v) localStorage.setItem(k, v)
  await cache.clear()
  projects.byWorkspace = {}
  session.user = null
  session.workspaces = []
  go('/login', true)
}

/** Undangan yang dibuka sebelum masuk disimpan sampai pengguna selesai masuk. */
const inviteKey = 'pending-invite'
export const pendingInvite = {
  get: () => localStorage.getItem(inviteKey),
  set: (t: string) => localStorage.setItem(inviteKey, t),
  clear: () => localStorage.removeItem(inviteKey),
}

export async function afterLogin() {
  await cache.clear()
  await refresh()
  go(pendingInvite.get() ? '/invite' : '/', true)
}

/** Mengambil token dari alamat lalu menghapusnya agar tidak tertinggal di riwayat. */
export function takeToken(): string {
  const t = location.hash.slice(1)
  if (t) history.replaceState(null, '', location.pathname)
  return t
}
