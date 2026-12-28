/** Pemberitahuan singkat di sudut layar. Dimuat terpisah agar halaman awal tetap ringan. */
export async function notify(text: string, kind: 'success' | 'error' = 'success') {
  const { toast } = await import('svelte-sonner')
  toast[kind](text, { duration: kind === 'error' ? 10_000 : 4000 })
}
