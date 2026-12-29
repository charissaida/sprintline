/** Salinan data terakhir di perangkat, hanya untuk dibaca saat offline. */
export const net = $state({ offline: false })

const STORE = 'reads'
let epoch = 0

function open(): Promise<IDBDatabase> {
  return new Promise((ok, fail) => {
    const r = indexedDB.open('sprintline', 4)
    r.onupgradeneeded = () => {
      // Bentuk data berubah: 2 deskripsi menjadi HTML, 3 proyek memuat sprint dan modul, 4 tampilan tersimpan.
      if (r.result.objectStoreNames.contains(STORE)) r.result.deleteObjectStore(STORE)
      r.result.createObjectStore(STORE)
    }
    r.onsuccess = () => ok(r.result)
    r.onerror = () => fail(r.error)
  })
}

async function run<T>(mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>, still = () => true): Promise<T | undefined> {
  try {
    const db = await open()
    try {
      if (!still()) return
      return await new Promise<T>((ok, fail) => {
        const tx = db.transaction(STORE, mode)
        const r = fn(tx.objectStore(STORE))
        tx.oncomplete = () => ok(r.result)
        tx.onerror = tx.onabort = () => fail(tx.error)
      })
    } finally {
      db.close()
    }
  } catch {
    return undefined // penyimpanan penuh atau diblokir: aplikasi tetap berjalan tanpa mode offline
  }
}

export const cache = {
  epoch: () => epoch,
  get: <T>(key: string) => run<T>('readonly', (s) => s.get(key)),
  /** Jawaban yang diminta sebelum logout tidak boleh tersimpan setelahnya. */
  put: (key: string, value: unknown, at: number) => run('readwrite', (s) => s.put(value, key), () => at === epoch),
  clear() {
    epoch++
    return run('readwrite', (s) => s.clear())
  },
}
