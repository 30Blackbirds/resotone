<script setup lang="ts">
// Rich text (US-R118): the words with a toolbar of what the field allows. The
// value is Portable Text, as it is stored.
//
// Not GTRichText: that one can hold six kinds of formatting and drops the
// rest, asks for links by address only, and has an undo of its own beside the
// page's. Its look is used here.
import { Editor, type NodeViewRenderer } from '@tiptap/core'
import type { MarkType } from '@tiptap/pm/model'
import { TextSelection } from '@tiptap/pm/state'
import { GTIcon } from '@grundtone/vue'
import AltPrompt from '~/components/editor/AltPrompt.vue'
import AssetCard from '~/components/editor/AssetCard.vue'
import TextLinkDialog from '~/components/editor/TextLinkDialog.vue'
import { cloneJson } from '~/utils/cloneJson'
import { randomKey } from '~/utils/editor/componentTree'
import { fromEditor, type Origins, originsOf, toEditor } from '~/utils/richText/convert'
import { NORMAL, type Obj, QUOTE } from '~/utils/richText/portableText'
import { extensions, type Format, insertObject, isList, newLink, selectedBlocks, setStyle, SHOWN, toggleList, withoutRefused } from '~/utils/richText/schema'
import { track } from '~/utils/telemetry'

defineOptions({ inheritAttrs: false })
const props = defineProps<{
  modelValue: unknown
  /** The formatting the field allows; all of it when it does not say. */
  formatting?: string[]
  placeholder?: string
  /** Shows the text alone, without the toolbar. */
  readonly?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: unknown[] | undefined] }>()
const { t } = useT()
const attrs = useAttrs()

const allows = (f: Format) => !props.formatting || props.formatting.includes(f)

// --- what is shown and what is written ----------------------------------------------

const stored = computed(() => (Array.isArray(props.modelValue) ? props.modelValue : []))
/** A value that is no rich text, left from before: said, and left alone until
 *  somebody writes here. */
const unreadable = computed(() => props.modelValue !== undefined && props.modelValue !== null && !Array.isArray(props.modelValue))

let origins: Origins = new Map()
let written: unknown[] | undefined
const text = (v: unknown) => JSON.stringify(v ?? null)

const host = useTemplateRef<HTMLElement>('host')
const editor = shallowRef<Editor>()
/** Counts the changes, so the toolbar follows the cursor. */
const beat = ref(0)

onMounted(() => {
  const value = cloneJson(stored.value)
  const made = new Editor({
    element: host.value!,
    injectCSS: false,
    enableInputRules: false,
    enablePasteRules: false,
    editable: !props.readonly,
    extensions: extensions(allows, !props.formatting, objectView),
    content: toEditor(value).json,
    // A text the editor cannot hold is an error, never an empty box.
    enableContentCheck: true,
    onContentError: ({ error }) => {
      throw error
    },
    editorProps: { attributes: area },
    onUpdate: ({ editor: e }) => {
      written = fromEditor(e.state.doc, origins, written ?? value)
      emit('update:modelValue', written)
    },
    onTransaction: () => void beat.value++,
  })
  origins = originsOf(value, made.state.doc)
  written = value
  editor.value = made
})
onBeforeUnmount(() => editor.value?.destroy())

// What was typed here comes back as the prop and is on screen already; showing
// it again would move the cursor. Anything else, an undo too, is shown.
watch(stored, (now) => {
  const e = editor.value
  if (!e || text(now) === text(written ?? [])) return
  const value = cloneJson(now)
  const at = e.state.selection.from
  const doc = e.schema.nodeFromJSON(toEditor(value).json)
  const tr = e.state.tr.replaceWith(0, e.state.doc.content.size, doc.content).setMeta(SHOWN, true)
  e.view.dispatch(tr.setSelection(TextSelection.near(tr.doc.resolve(Math.min(at, tr.doc.content.size)))))
  origins = originsOf(value, e.state.doc)
  written = value
})
watch(() => props.readonly, (r) => editor.value?.setEditable(!r, false))

const area = (): Record<string, string> => ({
  role: 'textbox',
  'aria-multiline': 'true',
  ...(props.readonly ? { 'aria-readonly': 'true', tabindex: '0' } : {}),
  ...Object.fromEntries(Object.entries(attrs).filter((a): a is [string, string] => typeof a[1] === 'string')),
})
// The names and the broken rules around the field change while it is open.
watch(() => ({ ...attrs }), () => editor.value?.setOptions({ editorProps: { attributes: area } }))

const isEmpty = computed(() => {
  void beat.value
  const doc = editor.value?.state.doc
  return !doc || (doc.childCount === 1 && doc.firstChild!.type.name === 'block' && !doc.firstChild!.childCount && !doc.firstChild!.attrs.listItem)
})

// --- images, and what Studio cannot edit --------------------------------------------

interface Box {
  id: string
  dom: HTMLElement
  value: unknown
  set: (value: Obj) => void
}
const boxes = shallowRef<Box[]>([])
const typeOf = (v: unknown) => String((v as Obj | null)?._type ?? '')
const isImage = (v: unknown) => typeOf(v) === 'image' && !!(v as Obj).asset

const objectView: NodeViewRenderer = ({ node, editor: e, getPos }) => {
  const dom = document.createElement('div')
  dom.className = 'rt__object'
  dom.setAttribute('contenteditable', 'false')
  const id = randomKey()
  const put = (value: unknown) => {
    const set = (next: Obj) => {
      const pos = getPos()
      if (pos !== undefined) e.view.dispatch(e.state.tr.setNodeAttribute(pos, 'value', next))
    }
    boxes.value = [...boxes.value.filter((b) => b.id !== id), { id, dom, value, set }]
  }
  put(node.attrs.value)
  return {
    dom,
    update(next) {
      if (next.type.name !== 'object') return false
      if (next.attrs.value !== node.attrs.value) put(next.attrs.value)
      node = next
      return true
    },
    ignoreMutation: () => true,
    stopEvent: (ev) => ev.target instanceof Element && !!ev.target.closest('button'),
    destroy: () => void (boxes.value = boxes.value.filter((b) => b.id !== id)),
  }
}
const withoutAlt = ({ alt: _, ...rest }: Obj, asset: string): Obj => ({ ...rest, asset })

const overlay = useMediaOverlay()
const prompt = useTemplateRef<InstanceType<typeof AltPrompt>>('prompt')
async function addImage() {
  const picked = await overlay.open({ kinds: ['image'] })
  const [file] = await prompt.value!.accept(picked ?? [], false)
  if (!file || !editor.value) return
  track('editor.asset_picked', { files: 1 })
  insertObject(editor.value, { _type: 'image', _key: randomKey(), asset: file.id })
  editor.value.commands.focus()
}

// --- links --------------------------------------------------------------------------

const linking = ref(false)
const current = computed<Obj | null>(() => {
  void beat.value
  return (editor.value?.getAttributes('link').value as Obj | undefined) ?? null
})
const canLink = computed(() => {
  void beat.value
  return !!current.value || editor.value?.state.selection.empty === false
})
function onLink(e: Editor, change: (type: MarkType) => void) {
  linking.value = false
  // The whole link, when the cursor is in one.
  e.chain().focus().extendMarkRange('link', current.value ? { value: current.value } : undefined).run()
  change(e.schema.marks.link!)
}
function saveLink(link: Obj) {
  const e = editor.value!
  const { href: _href, kind: _kind, target: _target, newTab: _tab, ...kept } = current.value ?? newLink({})
  onLink(e, () => e.chain().setMark('link', { value: { ...kept, ...link } }).run())
}
const removeLink = () => onLink(editor.value!, () => editor.value!.chain().unsetMark('link').run())

// --- the toolbar --------------------------------------------------------------------

const HEADINGS = ['h2', 'h3']
const style = computed(() => {
  void beat.value
  const found = editor.value ? new Set(selectedBlocks(editor.value.state).map((b) => b.node.attrs.style as string)) : new Set<string>()
  return found.size === 1 ? [...found][0]! : NORMAL
})
const headings = computed(() => {
  const all = HEADINGS.includes(style.value) || !/^h[1-6]$/.test(style.value) ? HEADINGS : [...HEADINGS, style.value].sort()
  return [{ value: NORMAL, label: t('Paragraph') }, ...all.map((h) => ({ value: h, label: t('Heading {level}', { level: h[1]! }) }))]
})

interface Tool {
  label: string
  /** An icon, or the letters of a button Grundtone has no icon for. */
  icon?: 'list' | 'link' | 'image'
  text?: string
  look?: string
  on?: boolean
  off?: boolean
  act: (e: Editor) => void
}
const tools = computed<Tool[]>(() => {
  void beat.value
  const e = editor.value
  if (!e) return []
  const mark = (name: string) => ({ on: e.isActive(name), act: () => void e.chain().focus().toggleMark(name).run() })
  const list = (kind: string) => ({ on: isList(e, kind), act: () => void toggleList(e, kind) })
  const all: [Format, Tool][] = [
    ['boldItalic', { label: t('Bold'), text: 'B', look: 'font-weight: 700', ...mark('strong') }],
    ['boldItalic', { label: t('Italic'), text: 'I', look: 'font-style: italic', ...mark('em') }],
    ['links', { label: t('Link'), icon: 'link', on: !!current.value, off: !canLink.value, act: () => void (linking.value = true) }],
    ['lists', { label: t('Bulleted list'), icon: 'list', ...list('bullet') }],
    ['lists', { label: t('Numbered list'), text: '1.', ...list('number') }],
    ['quotes', { label: t('Quote'), text: '”', on: style.value === QUOTE, act: () => void setStyle(e, style.value === QUOTE ? NORMAL : QUOTE) }],
    ['images', { label: t('Image'), icon: 'image', act: () => void addImage() }],
  ]
  return all.filter(([f]) => allows(f)).map(([, tool]) => tool)
})
function heading(value: string) {
  setStyle(editor.value!, value)
  editor.value!.commands.focus()
}

/** The change that takes away what the field does not allow, if there is any. */
const cleaning = computed(() => {
  void beat.value
  const tr = editor.value && withoutRefused(editor.value.state, allows)
  return tr?.docChanged ? tr : null
})
</script>

<template>
  <div class="gt-rich-text rt">
    <div v-if="!readonly" class="gt-rich-text__toolbar" role="group" :aria-label="t('Formatting')">
      <select v-if="allows('headings')" class="rz-input rt__style" :aria-label="t('Heading')" :value="style" @change="heading(($event.target as HTMLSelectElement).value)">
        <option v-for="h in headings" :key="h.value" :value="h.value">{{ h.label }}</option>
      </select>
      <button
        v-for="tool in tools"
        :key="tool.label"
        type="button"
        class="gt-rich-text__tool"
        :class="{ 'gt-rich-text__tool--active': tool.on }"
        :aria-label="tool.label"
        :title="tool.label"
        :aria-pressed="tool.on === undefined ? undefined : tool.on"
        :disabled="tool.off"
        @mousedown.prevent
        @click="tool.act(editor!)"
      >
        <GTIcon v-if="tool.icon" :name="tool.icon" size="sm" />
        <!-- Drawn by the style sheet: the name is what is read aloud. -->
        <span v-else class="rt__letter" :style="tool.look" :data-letter="tool.text" />
      </button>
      <button v-if="cleaning" type="button" class="gt-rich-text__tool rt__words" @mousedown.prevent @click="editor!.view.dispatch(cleaning)">
        {{ t('Remove formatting that is not allowed') }}
      </button>
    </div>
    <p v-if="unreadable && isEmpty" class="rz-field__hint rt__note">
      {{ t('This text is in a form Studio cannot show. It is kept as it is until you write here.') }}
    </p>
    <div ref="host" class="gt-rich-text__content rt__area" :data-placeholder="isEmpty && !readonly ? placeholder || t('Write…') : undefined" />
    <Teleport v-for="b in boxes" :key="b.id" :to="b.dom">
      <AssetCard v-if="isImage(b.value)" :value="b.value" :disabled="readonly" @update:value="b.set(withoutAlt(b.value as Obj, $event))" />
      <span v-else>
        <strong>{{ typeOf(b.value) || t('Unknown') }}</strong>
        {{ t('Shown on the site. It cannot be edited here.') }}
      </span>
    </Teleport>
    <TextLinkDialog :open="linking" :link="current" @close="linking = false" @save="saveLink" @remove="removeLink" />
    <AltPrompt ref="prompt" />
  </div>
</template>

<style>
.rt .ProseMirror {
  min-block-size: 6rem;
  outline: none;
  white-space: break-spaces;
  overflow-wrap: anywhere;
  font-variant-ligatures: none;
  counter-reset: l1 l2 l3 l4;
}
.rt .ProseMirror [contenteditable='false'] {
  white-space: normal;
}
.rt__area {
  position: relative;
}
.rt__area[data-placeholder]::before {
  content: attr(data-placeholder);
  position: absolute;
  color: var(--rz-text-muted);
  pointer-events: none;
}
.rt .ProseMirror > * {
  margin: 0 0 0.6em;
}
.rt .ProseMirror > :last-child {
  margin-bottom: 0;
}
.rt h1,
.rt h2 {
  font-size: 1.35em;
  font-weight: 600;
}
.rt h3 {
  font-size: 1.15em;
  font-weight: 600;
}
.rt h4,
.rt h5,
.rt h6 {
  font-size: 1em;
  font-weight: 600;
}
.rt blockquote {
  padding-inline-start: 12px;
  border-inline-start: 3px solid var(--rz-border);
}
.rt pre,
.rt code {
  font-family: ui-monospace, monospace;
  font-size: 0.92em;
}
.rt a {
  color: var(--rz-primary);
  text-decoration: underline;
}
/* A list item is a block with a level, as it is stored. */
.rt [data-list] {
  position: relative;
  margin-inline-start: calc(var(--level) * 1.6em) !important;
  margin-block-end: 0.25em !important;
}
.rt [data-list]::before {
  content: '•';
  position: absolute;
  inset-inline-start: -1.4em;
}
.rt [data-list='number']::before {
  content: counter(l1) '.';
}
.rt [data-list='number'][data-level='2']::before {
  content: counter(l2) '.';
}
.rt [data-list='number'][data-level='3']::before {
  content: counter(l3) '.';
}
.rt [data-list='number'][data-level='4']::before {
  content: counter(l4) '.';
}
.rt .ProseMirror > :not([data-list='number']) {
  counter-set: l1 l2 l3 l4;
}
.rt .ProseMirror > [data-list='bullet'][data-level='2'] {
  counter-set: l2 l3 l4;
}
.rt .ProseMirror > [data-list='bullet'][data-level='3'] {
  counter-set: l3 l4;
}
.rt .ProseMirror > [data-list='number'][data-level='1'] {
  counter-increment: l1;
  counter-set: l2 l3 l4;
}
.rt .ProseMirror > [data-list='number'][data-level='2'] {
  counter-increment: l2;
  counter-set: l3 l4;
}
.rt .ProseMirror > [data-list='number'][data-level='3'] {
  counter-increment: l3;
  counter-set: l4;
}
.rt .ProseMirror > [data-list='number'][data-level='4'] {
  counter-increment: l4;
}
.rt__object {
  padding: 8px 10px;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
}
.rt__object.ProseMirror-selectednode,
.rt__chip.ProseMirror-selectednode {
  outline: 2px solid var(--rz-primary);
}
.rt__chip {
  padding: 0 6px;
  border: 1px solid var(--rz-border);
  border-radius: 999px;
  font-size: 0.85em;
}
.rt__unknown {
  text-decoration: underline dotted;
}
.rt__style.rz-input {
  inline-size: auto;
  min-block-size: 0;
  block-size: 2rem;
  padding-block: 0;
}
.rt__letter::before {
  content: attr(data-letter);
}
.rt__words {
  font-family: inherit;
}
.rt__note {
  padding: 8px 12px 0;
}
</style>
