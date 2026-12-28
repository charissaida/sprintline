import type en from './en'
import { notify } from './notify'

/** Teks Indonesia sekaligus menjadi kunci, jadi teks tanpa terjemahan ditolak pemeriksa tipe. */
export type Key = keyof typeof en
export const langNames = { id: 'Indonesia', en: 'English' }
export type Lang = keyof typeof langNames

export const lang = $state<{ value: Lang }>({ value: 'id' })
let words = $state.raw<Partial<Record<Key, string>>>({})

/** {0}, {1}, … diganti dengan nilai yang diberikan. */
export function t(key: Key, ...values: (string | number)[]): string {
  return (words[key] ?? key).replace(/\{(\d)\}/g, (_, i) => String(values[i]))
}
export const locale = () => (lang.value === 'id' ? 'id-ID' : 'en-GB')

const wanted = (): Lang => (localStorage.getItem('lang') as Lang | null) ?? (/^(id|in)\b/i.test(navigator.language) ? 'id' : 'en')

/** Kamus Inggris hanya diunduh saat diperlukan. */
async function load(value: Lang) {
  words = value === 'en' ? (await import('./en')).default : {}
  lang.value = value
  document.documentElement.lang = value
}

export const startLang = () => load(wanted()).catch(() => {}) // gagal diunduh: tetap Indonesia

export async function setLang(value: Lang) {
  try {
    await load(value)
    localStorage.setItem('lang', value)
  } catch {
    notify(t('Bahasa tidak dapat dimuat. Periksa koneksi Anda.'), 'error')
  }
}

// Tab lain yang terbuka ikut berubah.
addEventListener('storage', startLang)
