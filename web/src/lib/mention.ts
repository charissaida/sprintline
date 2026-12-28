import { Node, type Editor } from '@tiptap/core'

export type Named = { id: string; name: string }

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

/** Orang yang cocok dengan "@nama" tepat sebelum kursor, beserta letak teks yang akan diganti. */
export function suggest(e: Editor, people: Named[]) {
  const { empty, $from, from } = e.state.selection
  if (!empty || !e.isEditable || e.isActive('codeBlock') || e.isActive('code')) return
  const typed = /(?:^|[\s(\ufffc])@([^@\ufffc]{0,40})$/.exec($from.parent.textBetween(0, $from.parentOffset, undefined, '\ufffc'))?.[1]
  if (typed === undefined) return
  const q = typed.toLowerCase()
  const list = people.filter(({ name }) => (' ' + name.toLowerCase()).includes(' ' + q)).slice(0, 6)
  return list.length ? { list, from: from - typed.length - 1, to: from } : undefined
}

export function insertMention(e: Editor, range: { from: number; to: number }, who: Named) {
  e.chain().focus().insertContentAt(range, [{ type: 'mention', attrs: { id: who.id, label: '@' + who.name } }, { type: 'text', text: ' ' }]).run()
}
