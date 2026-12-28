import { api } from './api'
import { session } from './state.svelte'

/** Notifikasi push untuk perangkat ini. `localStorage.push` berisi ID akun yang menyalakannya. */
export type PushState = 'unsupported' | 'denied' | 'off' | 'on'

async function registration() {
  if (!('serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window) || !session.pushKey) return
  // Server pengembangan Vite tidak memiliki service worker aplikasi, jadi hanya bagian push yang dipasang.
  return import.meta.env.DEV ? navigator.serviceWorker.register('/push.js') : navigator.serviceWorker.getRegistration()
}

export async function pushState(): Promise<PushState> {
  const reg = await registration()
  if (!reg) return 'unsupported'
  if (Notification.permission === 'denied') return 'denied'
  return localStorage.push === session.user?.id && (await reg.pushManager.getSubscription()) ? 'on' : 'off'
}

export async function enablePush() {
  // Izin diminta lebih dulu, karena Safari menolaknya jika sudah terlalu lama sejak tombol ditekan.
  if ((await Notification.requestPermission()) !== 'granted') return
  localStorage.push = session.user!.id
  try {
    await syncPush()
  } catch (e) {
    localStorage.removeItem('push')
    throw e
  }
}

export async function disablePush() {
  localStorage.removeItem('push')
  const sub = await (await registration())?.pushManager.getSubscription()
  if (!sub) return
  await sub.unsubscribe()
  await api('DELETE', '/push', { endpoint: sub.endpoint })
}

const sameKey = (sub: PushSubscription) => {
  const raw = String.fromCharCode(...new Uint8Array(sub.options.applicationServerKey ?? new ArrayBuffer(0)))
  return btoa(raw).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '') === session.pushKey
}

/** Mendaftarkan ulang perangkat ke sesi yang sekarang. Akun lain di perangkat ini tidak ikut menyala. */
export async function syncPush() {
  if (localStorage.push !== session.user?.id) return disablePush()
  const reg = await registration()
  if (!reg || Notification.permission !== 'granted') return
  let sub = await reg.pushManager.getSubscription()
  if (sub && !sameKey(sub)) {
    await sub.unsubscribe()
    sub = null
  }
  sub ??= await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: session.pushKey })
  const { endpoint, keys } = sub.toJSON()
  await api('PUT', '/push', { endpoint, p256dh: keys!.p256dh, auth: keys!.auth })
}
