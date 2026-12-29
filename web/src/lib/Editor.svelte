<script lang="ts">
  import { Editor, type Extensions } from '@tiptap/core'
  import StarterKit from '@tiptap/starter-kit'
  import Bold from '@lucide/svelte/icons/bold'
  import Code from '@lucide/svelte/icons/code'
  import Heading from '@lucide/svelte/icons/heading'
  import Italic from '@lucide/svelte/icons/italic'
  import Link from '@lucide/svelte/icons/link'
  import List from '@lucide/svelte/icons/list'
  import ListOrdered from '@lucide/svelte/icons/list-ordered'
  import { untrack, type Component, type Snippet } from 'svelte'
  import { t, type Key } from './i18n.svelte'
  import { Mention, suggest, type Named, type Option } from './mention'

  type Level = 2 | 3
  let {
    value,
    label,
    people = [],
    onchange,
    extensions = [],
    headings = [3],
    commands = [],
    more,
  }: {
    value: string
    label: string
    people?: Named[]
    onchange: (html: string) => void
    extensions?: Extensions
    /** Tingkat judul yang tersedia. Tombol di atas memakai yang pertama. */
    headings?: Level[]
    /** Pilihan yang muncul setelah mengetik "/". */
    commands?: Option[]
    /** Baris tombol tambahan. Angkanya naik setiap isi atau kursor berubah. */
    more?: Snippet<[Editor, number]>
  } = $props()
  const id = $props.id()
  let match = $state.raw<ReturnType<typeof suggest>>()
  let picked = $state(0)
  let place = $state({ left: 0, top: 0 })
  let dismissed = -1 // letak "@" atau "/" yang daftarnya ditutup dengan Escape
  let editor = $state.raw<Editor>()
  let tick = $state(0) // naik setiap isi atau kursor berubah, agar tombol aktif ikut diperbarui

  // Elemen yang tersedia harus sama dengan htmlPolicy di internal/api/html.go.
  function mount(element: HTMLElement) {
    const start = value
    const e = new Editor({
      element,
      content: start,
      injectCSS: false, // dilarang Content-Security-Policy, gayanya ada di app.css
      extensions: [Mention, ...extensions, StarterKit.configure({ heading: { levels: headings }, link: { openOnClick: false, defaultProtocol: 'https', protocols: ['http', 'https', 'mailto'] } })],
      editorProps: { attributes: { class: 'prose min-h-28 px-3 py-2 outline-none', role: 'textbox', 'aria-multiline': 'true', 'aria-label': label, 'aria-autocomplete': 'list' }, handleKeyDown: (_, k) => onkey(e, k) },
      onTransaction: () => {
        tick++
        look(e)
      },
      onBlur: () => (match = undefined),
      onUpdate: () => {
        const html = e.getHTML()
        onchange(html === before ? start : e.isEmpty ? '' : html)
      },
    })
    const before = e.getHTML()
    editor = e
    // autofocus bawaan Tiptap menunggu sesaat, dan ketikan di celah itu jatuh ke tombol lain.
    e.commands.setTextSelection(e.state.doc.content.size)
    e.view.focus()
    return () => e.destroy()
  }

  function look(e: Editor) {
    const m = suggest(e, people, commands)
    if (!m) dismissed = -1
    match = m && m.from !== dismissed ? m : undefined
    picked = 0
    if (!match) return
    const box = e.view.dom.parentElement!.getBoundingClientRect()
    const at = e.view.coordsAtPos(match.from)
    place = { left: Math.max(0, Math.min(at.left - box.left, box.width - 240)), top: at.bottom - box.top + 4 }
  }

  function onkey(e: Editor, k: KeyboardEvent) {
    if (!match || k.isComposing) return false
    if (k.key === 'ArrowDown') picked = (picked + 1) % match.list.length
    else if (k.key === 'ArrowUp') picked = (picked || match.list.length) - 1
    else if (k.key === 'Enter' || k.key === 'Tab') match.list[picked].run(e, match)
    else if (k.key === 'Escape') {
      dismissed = match.from
      match = undefined
      k.stopPropagation() // panel tugasnya tidak ikut tertutup
    } else return false
    return true
  }

  // Pembaca layar mengikuti pilihan tanpa memindahkan kursor dari tulisan.
  $effect(() => {
    const dom = editor?.view.dom
    if (!dom) return
    if (match) dom.setAttribute('aria-controls', id)
    else dom.removeAttribute('aria-controls')
    if (match) dom.setAttribute('aria-activedescendant', id + picked)
    else dom.removeAttribute('aria-activedescendant')
  })

  function setLink(e: Editor) {
    if (e.isActive('link')) return e.chain().focus().extendMarkRange('link').unsetLink().run()
    const url = prompt(t('Alamat tautan'))?.trim()
    if (!url) return
    const href = /^(https?:\/\/|mailto:)/i.test(url) ? url : 'https://' + url
    if (e.state.selection.empty) e.chain().focus().insertContent({ type: 'text', text: url, marks: [{ type: 'link', attrs: { href } }] }).run()
    else e.chain().focus().setLink({ href }).run()
  }

  const tools: [string, Key, Component, (e: Editor) => unknown][] = [
    ['bold', 'Tebal', Bold, (e) => e.chain().focus().toggleBold().run()],
    ['italic', 'Miring', Italic, (e) => e.chain().focus().toggleItalic().run()],
    ['heading', 'Judul bagian', Heading, (e) => e.chain().focus().toggleHeading({ level: headings[0] }).run()],
    ['bulletList', 'Daftar berpoin', List, (e) => e.chain().focus().toggleBulletList().run()],
    ['orderedList', 'Daftar bernomor', ListOrdered, (e) => e.chain().focus().toggleOrderedList().run()],
    ['codeBlock', 'Kode program', Code, (e) => e.chain().focus().toggleCodeBlock().run()],
    ['link', 'Tautan', Link, setLink],
  ]
  const active = (name: string) => tick >= 0 && !!editor?.isActive(name)
</script>

<div class="rounded-lg border border-input bg-card focus-within:border-ring">
  <div class={['border-b border-border', more && 'sticky top-0 z-10 rounded-t-lg bg-card']}>
  <div class="flex flex-wrap" role="group" aria-label={t('Format teks')}>
    {#each tools as [id, name, Icon, run] (id)}
      <button type="button" class="grid size-11 place-items-center rounded-lg text-muted-foreground hover:bg-border hover:text-foreground aria-pressed:bg-border aria-pressed:text-foreground" aria-label={t(name)} title={t(name)} aria-pressed={active(id)} onclick={() => editor && run(editor)}><Icon class="size-4" aria-hidden="true" /></button>
    {/each}
  </div>
  {#if more && editor}{@render more(editor, tick)}{/if}
  </div>
  <!-- untrack: isi yang berubah karena diketik tidak boleh membuat ulang editor. -->
  <div class="relative">
    <div {@attach (el) => untrack(() => mount(el))}></div>
    {#if match}
      <ul {id} role="listbox" aria-label={match.command ? t('Sisipkan') : t('Sebut seseorang')} class="absolute z-20 w-60 max-w-full rounded-lg border border-border bg-popover p-1 shadow-md" style:left={place.left + 'px'} style:top={place.top + 'px'} {@attach (el) => el.scrollIntoView({ block: 'nearest' })}>
        {#each match.list as p, i (p.id)}
          <!-- Papan ketik ditangani editor, yang tetap memegang fokus. -->
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <li id={id + i} role="option" aria-selected={i === picked} class="flex min-h-11 cursor-pointer items-center rounded-md px-3 text-sm hover:bg-muted aria-selected:bg-muted aria-selected:font-bold" onmousedown={(ev) => ev.preventDefault()} onclick={() => editor && match && p.run(editor, match)}>
            <span class="truncate">{p.name}</span>
          </li>
        {/each}
      </ul>
    {/if}
  </div>
</div>
{#if people.length || commands.length}
  <p class="hint mt-1">{commands.length ? t('Ketik / di baris kosong untuk menyisipkan judul, tabel, dan lainnya.') : ''} {people.length ? t('Ketik @ untuk menyebut seseorang.') : ''}</p>
{/if}
