import { locale } from '../lib/i18n.svelte'

const SIDE = 2000

/** Foto dari kamera diperkecil sebelum dikirim. Jika hasilnya tidak lebih kecil, berkas asli yang dipakai. */
export async function shrink(f: File): Promise<{ blob: Blob; name: string }> {
  const same = { blob: f, name: f.name }
  if (!/^image\/(jpeg|png|webp)$/.test(f.type)) return same
  try {
    const img = await createImageBitmap(f)
    const scale = Math.min(1, SIDE / Math.max(img.width, img.height))
    const canvas = document.createElement('canvas')
    canvas.width = Math.round(img.width * scale)
    canvas.height = Math.round(img.height * scale)
    canvas.getContext('2d')!.drawImage(img, 0, 0, canvas.width, canvas.height)
    img.close()
    const blob = await new Promise<Blob | null>((ok) => canvas.toBlob(ok, 'image/webp', 0.85))
    // Safari lama mengabaikan permintaan WebP dan memberi PNG.
    if (!blob || blob.size >= f.size || blob.type !== 'image/webp') return same
    return { blob, name: f.name.replace(/\.\w+$/, '') + '.webp' }
  } catch {
    return same // bukan gambar yang utuh: kirim apa adanya
  }
}

export function fileSize(n: number) {
  const mb = n >= 1024 * 1024
  return new Intl.NumberFormat(locale(), { maximumFractionDigits: mb ? 1 : 0 }).format(mb ? n / 1024 / 1024 : Math.ceil(n / 1024)) + (mb ? ' MB' : ' KB')
}
