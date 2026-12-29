<script lang="ts">
  import type { Editor } from '@tiptap/core'
  import { Table, TableCell, TableHeader, TableRow } from '@tiptap/extension-table'
  import { message } from '../lib/api'
  import EditorBase from '../lib/Editor.svelte'
  import { t, type Key } from '../lib/i18n.svelte'
  import type { Option } from '../lib/mention'
  import { notify } from '../lib/notify'
  import { mentionable, type ProjectData } from '../lib/project.svelte'

  let { data, tasks, value, onchange }: { data: ProjectData; tasks: string; value: string; onchange: (html: string) => void } = $props()
  let busy = $state(false)

  type Chain = ReturnType<Editor['chain']>
  const command = (name: Key, run: (c: Chain) => Chain): Option => ({ id: name, name: t(name), run: (e, at) => run(e.chain().focus().deleteRange(at)).run() })
  const commands = [
    command('Judul bagian', (c) => c.setHeading({ level: 2 })),
    command('Subjudul', (c) => c.setHeading({ level: 3 })),
    command('Daftar berpoin', (c) => c.toggleBulletList()),
    command('Daftar bernomor', (c) => c.toggleOrderedList()),
    command('Tabel', (c) => c.insertTable({ rows: 3, cols: 3, withHeaderRow: true })),
    command('Kutipan', (c) => c.setBlockquote()),
    command('Kode program', (c) => c.setCodeBlock()),
    command('Garis pemisah', (c) => c.setHorizontalRule()),
  ]
  const tableTools: [Key, (c: Chain) => Chain][] = [
    ['Tambah baris', (c) => c.addRowAfter()],
    ['Tambah kolom', (c) => c.addColumnAfter()],
    ['Hapus baris', (c) => c.deleteRow()],
    ['Hapus kolom', (c) => c.deleteColumn()],
    ['Hapus tabel', (c) => c.deleteTable()],
  ]
  // Lebar kolom tidak disimpan, sehingga elemennya cukup yang diizinkan server.
  const table = Table.extend({ addNodeView: () => null, renderHTML: () => ['table', ['tbody', 0]] })
  const escape = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;')

  /** Baris pertama menjadi judul, sisanya deskripsi. Teks di halaman lalu menaut ke tugasnya. */
  async function toTask(e: Editor) {
    let { from, to } = e.state.selection
    const lines = e.state.doc
      .textBetween(from, to, '\n', (n) => n.attrs.label ?? '\n')
      .split('\n')
      .map((l) => l.trim())
      .filter(Boolean)
    if (!lines.length) return
    const chars = [...lines[0]]
    const rest = chars.length > 250 ? lines : lines.slice(1)
    // Tulisan boleh terus berubah selama menunggu server.
    const follow = ({ transaction: tr }: { transaction: { mapping: { map: (at: number, side?: number) => number } } }) => {
      from = tr.mapping.map(from)
      to = tr.mapping.map(to, -1)
    }
    e.on('transaction', follow)
    busy = true
    try {
      const i = await data.create({ title: chars.slice(0, 250).join(''), description: rest.map((l) => `<p>${escape(l)}</p>`).join('') })
      if (!e.isDestroyed && from < to) e.chain().setTextSelection({ from, to }).setLink({ href: `${location.origin}${tasks}/${i.number}` }).setTextSelection(to).unsetMark('link').run()
      notify(t('{0} dibuat.', `${data.detail!.project.identifier}-${i.number}`))
    } catch (err) {
      notify(message(err), 'error')
    }
    e.off('transaction', follow)
    busy = false
  }
</script>

{#snippet more(e: Editor, tick: number)}
  {const inTable = $derived(tick >= 0 && e.isActive('table'))}
  <div class="flex min-h-11 flex-wrap items-center border-t border-border px-1">
    <button type="button" class="text-action disabled:cursor-not-allowed disabled:opacity-60" disabled={busy || (tick >= 0 && e.state.selection.empty)} title={t('Pilih teks dulu, lalu jadikan tugas')} onclick={() => toTask(e)}>{t('Jadikan tugas')}</button>
    {#if inTable}
      {#each tableTools as [name, run] (name)}<button type="button" class="text-action" onclick={() => run(e.chain().focus()).run()}>{t(name)}</button>{/each}
    {/if}
  </div>
{/snippet}

<EditorBase {value} label={t('Isi halaman')} people={mentionable(data)} {onchange} extensions={[table, TableRow, TableHeader, TableCell]} headings={[2, 3]} {commands} {more} />
