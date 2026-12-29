// Tanpa impor apa pun, agar dapat dijalankan langsung oleh Node.

/** Membaca teks berkas. Excel lama menyimpan bukan dalam UTF-8. */
export function decode(raw: ArrayBuffer): string {
  const b = new Uint8Array(raw)
  if (b[0] === 0xff && b[1] === 0xfe) return new TextDecoder('utf-16le').decode(raw)
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(raw)
  } catch {
    return new TextDecoder('windows-1252').decode(raw)
  }
}

/** Memecah CSV menjadi baris dan sel. Pemisahnya ditebak dari baris pertama. Baris kosong dibuang. */
export function parseCSV(text: string): string[][] {
  text = text.replaceAll('\0', '')
  const head = text.replace(/"[^"]*"/g, '').split(/[\r\n]/, 1)[0]
  const sep = [',', ';', '\t'].reduce((a, b) => (head.split(b).length > head.split(a).length ? b : a))
  const rows: string[][] = []
  let row: string[] = []
  let cell = ''
  let quoted = false
  const endCell = () => {
    row.push(cell.trim())
    cell = ''
  }
  const endRow = () => {
    endCell()
    if (row.some(Boolean)) rows.push(row)
    row = []
  }
  for (let i = 0; i < text.length; i++) {
    const c = text[i]
    if (quoted) {
      if (c !== '"') cell += c
      else if (text[i + 1] === '"') cell += text[++i]
      else quoted = false
    } else if (c === '"' && !cell.trim()) {
      quoted = true
      cell = ''
    } else if (c === sep) endCell()
    else if (c === '\n') endRow()
    else if (c !== '\r') cell += c
    else if (text[i + 1] !== '\n') endRow()
  }
  endRow()
  // Tanda petik di depan rumus dipasang oleh ekspor Sprintline, lihat plain di internal/api/transfer.go.
  return rows.map((r) => r.map((v) => v.replace(/(^|[,;\t\r\n])'(?=[=+\-@＝＋－＠])/g, '$1')))
}

const months = ['jan', 'feb', 'mar', 'apr', 'mei|may', 'jun', 'jul', 'agu|agt|aug', 'sep', 'okt|oct', 'nov', 'des|dec'].map((m) => new RegExp(`^(${m})`, 'i'))
const slashed = /^(\d{1,2})[/.-](\d{1,2})[/.-](\d{4}|\d{2})(?!\d)/

/** Tanggal menjadi YYYY-MM-DD, atau kosong jika tidak dikenali. */
export function parseDate(v: string, dayFirst: boolean): string {
  let y = 0
  let m = 0
  let d = 0
  let r
  if ((r = v.match(/^(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})(?!\d)/))) [y, m, d] = [+r[1], +r[2], +r[3]]
  else if ((r = v.match(slashed))) [y, m, d] = dayFirst ? [+r[3], +r[2], +r[1]] : [+r[3], +r[1], +r[2]]
  else if ((r = v.match(/^(\d{1,2})[ /-]([a-z]{3,})\.?[ /-](\d{4}|\d{2})(?!\d)/i))) [y, m, d] = [+r[3], months.findIndex((x) => x.test(r![2])) + 1, +r[1]]
  else if ((r = v.match(/^([a-z]{3,})\.? (\d{1,2}),? (\d{4})/i))) [y, m, d] = [+r[3], months.findIndex((x) => x.test(r![1])) + 1, +r[2]]
  if (y < 100) y += 2000
  const at = new Date(Date.UTC(y, m - 1, d))
  return y >= 1970 && y < 2200 && m > 0 && at.getUTCMonth() === m - 1 && at.getUTCDate() === d ? at.toISOString().slice(0, 10) : ''
}

/** Urutan tanggal seperti 03/04/2026: true hari dulu, false bulan dulu, null tidak dapat dipastikan. undefined jika tidak ada yang berbentuk begitu. */
export function dateOrder(values: string[]): boolean | null | undefined {
  const pairs = values.flatMap((v) => (slashed.test(v) ? [v.match(slashed)!] : []))
  if (!pairs.length) return undefined
  if (pairs.some((p) => +p[1] > 12)) return true
  if (pairs.some((p) => +p[2] > 12)) return false
  return null
}

export const plainKey = (s: string) => s.toLowerCase().replace(/[\s_-]+/g, ' ').trim()

const headers: Record<string, string> = {
  title: 'judul|title|summary|name|nama|card name|task|task name|tugas|issue|nama tugas|subject',
  description: 'deskripsi|description|desc|card description|keterangan|notes|catatan|body',
  state: 'status|state|list|list name|kolom|section|section/column|column',
  priority: 'prioritas|priority',
  assignee: 'penanggung jawab|assignee|assignees|assigned to|members|petugas|pic|owner',
  labels: 'label|labels|tags|tag|kategori',
  start_date: 'mulai|tanggal mulai|start|start date',
  due_date: 'tenggat|due|due date|deadline|jatuh tempo|batas waktu|target date|end date|tanggal selesai',
  estimate: 'poin|points|estimate|estimasi|story points|story point estimate|custom field (story points)',
  cycle: 'sprint|cycle|iteration',
  module: 'modul|module|epic|epic name|component|components',
}
export const importFields = Object.keys(headers)

/** Kolom untuk tiap isian, menurut nama kolomnya. -1 berarti tidak ada. */
export function guessColumns(head: string[]): Record<string, number> {
  const keys = head.map(plainKey)
  return Object.fromEntries(
    Object.entries(headers).map(([f, names]) => [f, names.split('|').map((n) => keys.indexOf(n)).find((i) => i >= 0) ?? -1]),
  )
}

const words = (list: Record<string, string>) => new Map(Object.entries(list).flatMap(([k, v]) => v.split('|').map((w) => [w, k] as const)))
const groupWords = words({
  backlog: 'backlog|icebox|ide|ideas',
  unstarted: 'todo|to do|open|new|baru|rencana|belum mulai|not started|selected for development|next',
  started: 'in progress|doing|started|wip|dikerjakan|berjalan|proses|sedang dikerjakan|in review|review|testing|ditinjau',
  completed: 'done|closed|resolved|complete|completed|finished|selesai|beres',
  cancelled: 'cancelled|canceled|dibatalkan|batal|won\'t do|wontfix|duplicate',
})
const priorityWords = words({
  urgent: 'urgent|highest|critical|blocker|mendesak|p0|darurat',
  high: 'high|tinggi|major|p1|penting',
  medium: 'medium|normal|sedang|p2',
  low: 'low|lowest|minor|trivial|rendah|p3|p4',
  none: 'none|no priority|tanpa prioritas',
})
export const guessGroup = (v: string) => groupWords.get(plainKey(v))
export const guessPriority = (v: string) => priorityWords.get(plainKey(v))

const escape = (s: string) => s.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')
/** Teks biasa menjadi paragraf, sehingga HTML di dalam berkas tampil apa adanya. */
export const toHTML = (s: string) =>
  s
    .replace(/\r\n?/g, '\n')
    .split(/\n{2,}/)
    .filter((p) => p.trim())
    .map((p) => `<p>${escape(p.trim()).replaceAll('\n', '<br>')}</p>`)
    .join('')
