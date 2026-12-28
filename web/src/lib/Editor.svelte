<script lang="ts">
  import { Editor } from '@tiptap/core'
  import StarterKit from '@tiptap/starter-kit'
  import Bold from '@lucide/svelte/icons/bold'
  import Code from '@lucide/svelte/icons/code'
  import Heading from '@lucide/svelte/icons/heading'
  import Italic from '@lucide/svelte/icons/italic'
  import Link from '@lucide/svelte/icons/link'
  import List from '@lucide/svelte/icons/list'
  import ListOrdered from '@lucide/svelte/icons/list-ordered'
  import { untrack, type Component } from 'svelte'
  import { t, type Key } from './i18n.svelte'

  let { value, label, onchange }: { value: string; label: string; onchange: (html: string) => void } = $props()
  let editor = $state.raw<Editor>()
  let tick = $state(0) // naik setiap isi atau kursor berubah, agar tombol aktif ikut diperbarui

  // Elemen yang tersedia harus sama dengan htmlPolicy di internal/api/html.go.
  function mount(element: HTMLElement) {
    const start = value
    const e = new Editor({
      element,
      content: start,
      autofocus: 'end',
      injectCSS: false, // dilarang Content-Security-Policy, gayanya ada di app.css
      extensions: [StarterKit.configure({ heading: { levels: [3] }, link: { openOnClick: false, defaultProtocol: 'https', protocols: ['http', 'https', 'mailto'] } })],
      editorProps: { attributes: { class: 'prose min-h-28 px-3 py-2 outline-none', role: 'textbox', 'aria-multiline': 'true', 'aria-label': label } },
      onTransaction: () => tick++,
      onUpdate: () => {
        const html = e.getHTML()
        onchange(html === before ? start : e.isEmpty ? '' : html)
      },
    })
    const before = e.getHTML()
    editor = e
    return () => e.destroy()
  }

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
    ['heading', 'Judul bagian', Heading, (e) => e.chain().focus().toggleHeading({ level: 3 }).run()],
    ['bulletList', 'Daftar berpoin', List, (e) => e.chain().focus().toggleBulletList().run()],
    ['orderedList', 'Daftar bernomor', ListOrdered, (e) => e.chain().focus().toggleOrderedList().run()],
    ['codeBlock', 'Kode program', Code, (e) => e.chain().focus().toggleCodeBlock().run()],
    ['link', 'Tautan', Link, setLink],
  ]
  const active = (name: string) => tick >= 0 && !!editor?.isActive(name)
</script>

<div class="rounded-lg border border-input bg-card focus-within:border-ring">
  <div class="flex flex-wrap border-b border-border" role="group" aria-label={t('Format teks')}>
    {#each tools as [id, name, Icon, run] (id)}
      <button type="button" class="grid size-11 place-items-center rounded-lg text-muted-foreground hover:bg-border hover:text-foreground aria-pressed:bg-border aria-pressed:text-foreground" aria-label={t(name)} title={t(name)} aria-pressed={active(id)} onclick={() => editor && run(editor)}><Icon class="size-4" aria-hidden="true" /></button>
    {/each}
  </div>
  <!-- untrack: isi yang berubah karena diketik tidak boleh membuat ulang editor. -->
  <div {@attach (el) => untrack(() => mount(el))}></div>
</div>
