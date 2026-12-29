import { Node, type Editor, type Range } from '@tiptap/core'

export type Named = { id: string; name: string }
/** Satu pilihan pada daftar yang muncul di dekat kursor. */
export type Option = Named & { run: (e: Editor, at: Range) => unknown }

// Bentuknya harus sama dengan htmlPolicy di internal/api/html.go dan mentionPattern di internal/store.
export const Mention = Node.create({
  name: 'mention',
  group: 'inline',
  inline: true,
  atom: true,
  selectable: false,
  addAttributes: () => ({
    id: { parseHTML: (el: HTMLElement) => el.dataset.mention, renderHTML: (a: Record<string, string>) => ({ 'data-mention': a.id }) },
    label: { parseHTML: (el: HTMLElement) => el.textContent, rendered: false },
  }),
  parseHTML: () => [{ tag: 'span[data-mention]' }],
  renderHTML: ({ node, HTMLAttributes }) => ['span', HTMLAttributes, node.attrs.label],
  renderText: ({ node }) => node.attrs.label,
})

/** Pilihan untuk "@nama" di mana saja atau "/perintah" di awal paragraf, beserta letak teks yang akan diganti. */
export function suggest(e: Editor, people: Named[], commands: Option[]) {
  const { empty, $from, from } = e.state.selection
  if (!empty || !e.isEditable || e.isActive('codeBlock') || e.isActive('code')) return
  const before = $from.parent.textBetween(0, $from.parentOffset, undefined, '\ufffc')
  // Perintah hanya di paragraf terluar, karena tabel di dalam tabel atau daftar sulit dibaca.
  const command = $from.depth === 1 && $from.parent.type.name === 'paragraph' ? /^\/([^/\ufffc]{0,30})$/.exec(before)?.[1] : undefined
  const typed = command ?? /(?:^|[\s(\ufffc])@([^@\ufffc]{0,40})$/.exec(before)?.[1]
  if (typed === undefined) return
  const q = ' ' + typed.toLowerCase()
  const match = ({ name }: Named) => (' ' + name.toLowerCase()).includes(q)
  const list: Option[] = command !== undefined ? commands.filter(match) : people.filter(match).slice(0, 6).map((p) => ({ ...p, run: mention(p) }))
  return list.length ? { list, command: command !== undefined, from: from - typed.length - 1, to: from } : undefined
}

const mention = (who: Named) => (e: Editor, at: Range) =>
  e.chain().focus().insertContentAt(at, [{ type: 'mention', attrs: { id: who.id, label: '@' + who.name } }, { type: 'text', text: ' ' }]).run()
