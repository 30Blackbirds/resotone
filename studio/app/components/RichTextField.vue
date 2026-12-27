<script setup lang="ts">
// RichTextField — INTERIM rich-text editor (bold/italic/H2/H3/lists/link),
// HTML output. Placeholder for grundtone's GTRichText organism (grundtone PR
// #96: ProseMirror-JSON v-model + HTML-getter + SSR-static render). When that
// publishes we swap this component for <GTRichText> and store portable-text
// JSON instead of HTML — the delivery contract already carries `format` so the
// swap is renderer-local. Until then: a constrained contenteditable that emits
// the same limited HTML the blog renderer expects (§F rich_text format:"html").
//
// Client-only (contenteditable needs the DOM); SSR renders a static fallback.
defineOptions({ inheritAttrs: false })
const { t } = useT()
const props = defineProps<{ modelValue: string; placeholder?: string; /** Shows the text alone, without the toolbar (US-R118). */ readonly?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [string] }>()

import { sanitizeRichText } from '~/utils/sanitize'

const el = ref<HTMLElement | null>(null)

// 🔴 Every innerHTML write goes through the sanitizer: the stored body is
// written by other editors, and unsanitized it ran onerror/onbegin handlers in
// the Studio's own origin. Emits are sanitized too, so what is saved is clean.

// What was typed here comes back as the prop and is on screen already; writing
// it again would lose the caret. Anything else, an undo too, is written.
let typed: string | undefined
watch(
  () => props.modelValue,
  (v) => {
    if (v === typed) return
    typed = undefined
    const clean = sanitizeRichText(v || '')
    if (el.value && el.value.innerHTML !== clean) {
      el.value.innerHTML = clean
    }
  },
)
onMounted(() => {
  if (el.value) el.value.innerHTML = sanitizeRichText(props.modelValue || '')
})

function emitHtml() {
  if (!el.value) return
  typed = sanitizeRichText(el.value.innerHTML)
  emit('update:modelValue', typed)
}

// Constrained command set — mirrors the blog renderer's allow-list so authors
// can't produce blocks the delivery/render path won't honor.
function cmd(command: string, value?: string) {
  el.value?.focus()
  document.execCommand(command, false, value)
  emitHtml()
}
function block(tag: string) {
  cmd('formatBlock', tag)
}
function link() {
  const url = globalThis.prompt(t('Link URL:'))
  if (url) cmd('createLink', url)
}

const tools = computed(() => [
  { label: 'B', title: t('Bold'), style: 'font-weight:700', act: () => cmd('bold') },
  { label: 'I', title: t('Italic'), style: 'font-style:italic', act: () => cmd('italic') },
  { label: 'H2', title: t('Heading 2'), style: '', act: () => block('h2') },
  { label: 'H3', title: t('Heading 3'), style: '', act: () => block('h3') },
  { label: t('Paragraph'), title: t('Paragraph'), style: '', act: () => block('p') },
  { label: t('Quote'), title: t('Quote'), style: '', act: () => block('blockquote') },
  { label: t('Bulleted list'), title: t('Bulleted list'), style: '', act: () => cmd('insertUnorderedList') },
  { label: t('Numbered list'), title: t('Numbered list'), style: '', act: () => cmd('insertOrderedList') },
  { label: t('Link'), title: t('Link'), style: '', act: link },
  { label: t('Clear formatting'), title: t('Clear formatting'), style: '', act: () => cmd('removeFormat') },
])
</script>

<template>
  <div class="rz-rte">
    <div v-if="!readonly" class="rz-rte__bar">
      <button
        v-for="t in tools"
        :key="t.label"
        type="button"
        class="rz-rte__btn"
        :title="t.title"
        :style="t.style"
        @mousedown.prevent="t.act()"
      >
        {{ t.label }}
      </button>
      <span class="rz-rte__tag">{{ t('interim · GTRichText swap pending') }}</span>
    </div>
    <!-- Studio is a SPA (ssr:false), so no ClientOnly needed — and using it here
         would defer the div past onMounted, leaving el null and the content
         unpopulated. Render the contenteditable directly. -->
    <div
      ref="el"
      v-bind="$attrs"
      class="rz-rte__area"
      :contenteditable="!readonly"
      :data-placeholder="readonly ? '' : placeholder || t('Write…')"
      @input="emitHtml"
      @blur="emitHtml"
    />
  </div>
</template>

<style scoped>
.rz-rte {
  border: 1px solid var(--rz-border, #dee2e6);
  border-radius: var(--rz-radius-md, 9px);
  overflow: hidden;
  background: var(--rz-raised, #fff);
}
.rz-rte__bar {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
  align-items: center;
  padding: 5px 6px;
  border-bottom: 1px solid var(--rz-border, #dee2e6);
  background: var(--rz-surface, #f8f9fa);
}
.rz-rte__btn {
  min-width: 26px;
  height: 26px;
  padding: 0 7px;
  border: 1px solid transparent;
  border-radius: 5px;
  background: transparent;
  color: var(--rz-text, #1b1a2e);
  font-size: 12.5px;
  cursor: pointer;
}
.rz-rte__btn:hover {
  background: var(--rz-surface-2, #ece9e2);
  border-color: var(--rz-border, #dee2e6);
}
.rz-rte__tag {
  margin-left: auto;
  font-size: 10px;
  color: var(--rz-text-muted, #5c636a);
  font-family: ui-monospace, monospace;
}
.rz-rte__area {
  min-height: 120px;
  padding: 12px 14px;
  font-size: 15px;
  line-height: 1.6;
  color: var(--rz-text, #1b1a2e);
  outline: none;
}
.rz-rte__area:empty::before {
  content: attr(data-placeholder);
  color: var(--rz-text-muted, #9a9ab0);
}
.rz-rte__area :deep(h2) {
  font-size: 20px;
  font-weight: 600;
  margin: 12px 0 6px;
}
.rz-rte__area :deep(h3) {
  font-size: 17px;
  font-weight: 600;
  margin: 10px 0 5px;
}
.rz-rte__area :deep(blockquote) {
  border-left: 3px solid var(--rz-primary, #dc3545);
  margin: 10px 0;
  padding-left: 12px;
  color: var(--rz-text-muted, #5c636a);
}
.rz-rte__area :deep(a) {
  color: var(--rz-primary, #dc3545);
}
</style>
