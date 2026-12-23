<script setup lang="ts">
import { GTIcon } from '@grundtone/vue'
import FieldForm from '~/components/editor/FieldForm.vue'
import { titleField, titleText } from '~/utils/fieldLayout'
import type { BlockType, Field } from '~/composables/useResonans'

// BlockEditor — the visual block editor. Renders a `blocks` field:
// an ordered, editable list of blocks. Fully schema-driven — each block's fields
// come from the schema block-registry (blockDefs), so NO block type is hardcoded
// here; a new block in the YAML registry just works. Supports add (from the
// doc-type's `allow`-list), reorder, delete, and nesting (a block whose field is
// itself `blocks`, e.g. columns → SchemaField → BlockEditor recursively).
type Block = Record<string, unknown> & { _type: string }

const { t } = useT()

const props = defineProps<{
  modelValue: unknown
  allow?: string[]
  blockDefs: BlockType[]
  path?: string // body path of this blocks field, e.g. "body"
  locale?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [Block[]] }>()

const blocks = computed<Block[]>(() =>
  Array.isArray(props.modelValue) ? (props.modelValue as Block[]) : [],
)

function defFor(type: string): BlockType | undefined {
  return props.blockDefs.find((b) => b.name === type)
}

// Only offer blocks this field allows; fall back to the whole registry if the
// field declared no allow-list.
const palette = computed<string[]>(() =>
  props.allow && props.allow.length ? props.allow : props.blockDefs.map((b) => b.name),
)
const showPalette = ref(false)

function commit(next: Block[]) {
  emit('update:modelValue', next)
}

// 🔴 A NEW rich_text BLOCK DECLARES THAT IT HOLDS HTML, because the editor this
// Studio ships produces HTML.
//
// Measured 2026-10-01: `format` defaults to "portable_text"
// (internal/schema/schemas/blocks.yaml), and the server sanitizes HTML only where
// the block SAYS it is HTML — outside that position it runs stripUnsafeHrefs and
// leaves the string alone, which internal/schema/sanitize_test.go asserts on
// purpose ("the portable_text <img> stays TEXT, not markup"). That is the contract,
// not a hole. But the Studio was writing HTML and labelling it as text, so two
// things followed: a consumer honouring the contract renders the markup as visible
// characters, and the server-side HTML sanitizer never ran on Studio-authored
// content at all. The Studio sanitizes on emit, but a client-side sanitizer is not
// a boundary.
//
// This is also the first step of the GTRichText swap: without the label, documents
// written by the interim editor carry HTML in a field the contract calls text, and
// nothing afterwards could tell them apart from real portable text in order to
// migrate them.
//
// When <GTRichText> replaces RichTextField and the Studio stores structured
// content, this line goes away with it — a block that genuinely holds portable
// text must NOT claim to hold HTML.
const htmlAuthoringBlocks = new Set(['rich_text'])

// One block is open at a time: the list reads as rows and the open row shows
// its fields (the prototype's block list). Reordering keeps the open row open.
const openIdx = ref<number | null>(null)
function toggle(i: number) {
  openIdx.value = openIdx.value === i ? null : i
}

// A quiet one-line summary under the block name: the first text the block holds.
function summaryOf(block: Block): string {
  for (const f of fieldsOf(block)) {
    // `format` says how a block is stored, not what it says.
    if (f.type === 'enum' || f.name === 'format') continue
    let v = block[f.name]
    // A translated field holds one string per locale: show the first one.
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      v = Object.values(v as Record<string, unknown>).find((x) => typeof x === 'string' && x.trim())
    }
    if (typeof v === 'string' && v.trim() && !/^[0-9a-f]{8}-[0-9a-f]{4}-/i.test(v)) {
      const plain = v.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim()
      if (plain) return plain.length > 80 ? `${plain.slice(0, 77)}...` : plain
    }
  }
  return ''
}

// What names the block in the list: its title field's value (US-R240), else the
// component's name.
function titleOf(block: Block): string {
  const f = titleField(fieldsOf(block))
  return f ? titleText(f, block[f.name], props.locale) : ''
}

function addBlock(type: string) {
  const block: Block = { _type: type }
  if (htmlAuthoringBlocks.has(type)) block.format = 'html'
  commit([...blocks.value, block])
  openIdx.value = blocks.value.length
  showPalette.value = false
}
function removeAt(i: number) {
  const next = [...blocks.value]
  next.splice(i, 1)
  openIdx.value = null
  commit(next)
}
function move(i: number, dir: -1 | 1) {
  const j = i + dir
  if (j < 0 || j >= blocks.value.length) return
  const next = [...blocks.value]
  ;[next[i], next[j]] = [next[j] as Block, next[i] as Block]
  if (openIdx.value === i) openIdx.value = j
  else if (openIdx.value === j) openIdx.value = i
  commit(next)
}
function setField(i: number, name: string, value: unknown) {
  const next = blocks.value.map((b, idx) => (idx === i ? { ...b, [name]: value } : b))
  commit(next)
}

// Fields to render for a block = its schema def's fields (the `_type` key is the
// discriminator, not an editable field).
function fieldsOf(block: Block): Field[] {
  return defFor(block._type)?.fields ?? []
}
</script>

<template>
  <div class="rz-be">
    <div v-if="!blocks.length" class="rz-be__empty">{{ t('No blocks yet.') }}</div>

    <div
      v-for="(block, i) in blocks"
      :key="i"
      class="rz-be__block"
      :class="{ 'rz-be__block--open': openIdx === i }"
      :data-field-path="path ? `${path}.${i}` : undefined"
    >
      <div class="rz-be__head">
        <button type="button" class="rz-be__row" :aria-expanded="openIdx === i" @click="toggle(i)">
          <span class="rz-be__tile" aria-hidden="true">
            <GTIcon name="layout-grid" size="sm" />
          </span>
          <span class="rz-be__label">
            <span class="rz-be__type">{{ titleOf(block) || block._type }}</span>
            <span v-if="!defFor(block._type)" class="rz-be__unknown">{{ t('unknown block, not in the schema') }}</span>
            <span v-else-if="titleOf(block)" class="rz-be__summary">{{ block._type }}</span>
            <span v-else-if="summaryOf(block)" class="rz-be__summary">{{ summaryOf(block) }}</span>
          </span>
        </button>
        <div class="rz-be__ctrls">
          <button type="button" class="rz-be__ctrl" :title="t('Up')" :aria-label="t('Up')" :disabled="i === 0" @click="move(i, -1)"><GTIcon name="chevron-up" size="sm" /></button>
          <button type="button" class="rz-be__ctrl" :title="t('Down')" :aria-label="t('Down')" :disabled="i === blocks.length - 1" @click="move(i, 1)"><GTIcon name="chevron-down" size="sm" /></button>
          <button type="button" class="rz-be__ctrl rz-be__ctrl--del" :title="t('Delete')" :aria-label="t('Delete')" @click="removeAt(i)"><GTIcon name="close" size="sm" /></button>
        </div>
      </div>
      <div v-show="openIdx === i" class="rz-be__body">
        <FieldForm
          :fields="fieldsOf(block)"
          :values="block"
          :block-defs="blockDefs"
          :path="path ? `${path}.${i}` : undefined"
          :locale="locale"
          @update="(name, v) => setField(i, name, v)"
        />
      </div>
    </div>

    <div class="rz-be__add">
      <button type="button" class="rz-btn" @click="showPalette = !showPalette"><GTIcon name="plus" size="sm" /> {{ t('Add block') }}</button>
      <div v-if="showPalette" class="rz-be__palette">
        <button v-for="name in palette" :key="name" type="button" class="rz-be__pill" @click="addBlock(name)">
          {{ name }}
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.rz-be {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.rz-be__empty {
  color: var(--rz-text-muted, #5c636a);
  font-size: 14px;
  padding: 8px 0;
}
.rz-be__block {
  border-radius: 8px;
}
.rz-be__block--open {
  background: var(--rz-primary-tint, #f8d7da);
}
.rz-be__head {
  display: flex;
  align-items: center;
  gap: 4px;
}
.rz-be__row {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 52px;
  padding: 8px 12px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--rz-text, #212529);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.rz-be__row:hover {
  background: var(--rz-bg-subtle, #f1f3f5);
}
.rz-be__block--open .rz-be__row:hover {
  background: transparent;
}
.rz-be__tile {
  width: 32px;
  height: 32px;
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 8px;
  background: var(--rz-bg-subtle, #f1f3f5);
  color: var(--rz-text-muted, #5c636a);
}
.rz-be__block--open .rz-be__tile {
  background: var(--rz-bg, #fff);
  color: var(--rz-primary, #dc3545);
}
.rz-be__label {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.rz-be__type {
  font-weight: 600;
}
.rz-be__summary {
  color: var(--rz-text-muted, #5c636a);
  font-size: 14px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.rz-be__unknown {
  font-size: 13px;
  color: var(--rz-danger, #dc3545);
}
.rz-be__ctrls {
  display: flex;
  gap: 4px;
  padding-right: 8px;
}
.rz-be__ctrl {
  width: 32px;
  height: 32px;
  border: 1px solid var(--rz-border, #dee2e6);
  border-radius: 8px;
  background: var(--rz-raised, #fff);
  cursor: pointer;
  color: var(--rz-text, #212529);
  display: inline-flex;
  align-items: center;
  justify-content: center;
}
.rz-be__ctrl:disabled {
  opacity: 0.4;
  cursor: default;
}
.rz-be__ctrl--del:hover {
  color: var(--rz-primary-dark, #b02a37);
  border-color: var(--rz-primary-border, #f1aeb5);
}
.rz-be__body {
  padding: 4px 12px 16px 56px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.rz-be__add {
  position: relative;
  margin-top: 8px;
}
.rz-be__palette {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 8px;
  padding: 12px;
  border: 1px dashed var(--rz-border-strong, #ced4da);
  border-radius: 8px;
}
.rz-be__pill {
  font-size: 14px;
  padding: 8px 16px;
  border: 1px solid var(--rz-border, #dee2e6);
  border-radius: 999px;
  background: var(--rz-raised, #fff);
  color: var(--rz-text, #212529);
  cursor: pointer;
}
.rz-be__pill:hover {
  border-color: var(--rz-primary, #dc3545);
  color: var(--rz-primary-dark, #b02a37);
}
</style>
