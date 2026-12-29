import { api } from './api'
import { session } from './state.svelte'

export type Note = {
  id: string
  type: 'mention' | 'assigned' | 'comment'
  actor: string
  issue_id?: string
  page_id?: string
  number: number
  title: string
  identifier: string
  workspace: string
  read: boolean
  created_at: number
}

/** Jumlah notifikasi yang belum dibaca. `changed` naik setiap kali server mengabarkan perubahan. */
export const inbox = $state({ unread: 0, changed: 0, visible: !document.hidden })

export async function checkInbox() {
  if (!session.user || document.hidden) return
  const n = await api<{ unread: number }>('GET', '/notifications/unread').catch(() => null)
  if (!n) return
  if (n.unread !== inbox.unread) inbox.changed++
  inbox.unread = n.unread
}

/** Tanpa ID berarti semua yang datang sampai `until`. */
export async function markRead(body: { issue_id: string } | { page_id: string } | { until: number }) {
  await api('POST', '/notifications/read', body)
  await checkInbox()
}

document.addEventListener('visibilitychange', () => {
  inbox.visible = !document.hidden
  checkInbox()
})
// Proyek yang terbuka mengabarkan langsung. Halaman lain cukup bertanya sesekali.
setInterval(checkInbox, 60_000)
