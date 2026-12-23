<script setup lang="ts">
// The fields of a component in the order editors see them (US-R215): dragged
// by the grip, or moved with the arrow keys while the grip has focus. A line
// shows where a dragged field lands. The order is the draft's until Save.
// TODO(grundtone): a reorderable list with drag and keyboard moves, and a grip
// icon; until they ship the rows are drawn here and "menu" is the grip.
import { GTIcon } from '@grundtone/vue'
import type { DraftField } from '~/utils/componentDraft'
import { typeLabels } from '~/utils/fieldOptions'

const props = defineProps<{ fields: DraftField[]; selected: string; canEdit: boolean }>()
const emit = defineEmits<{ select: [key: string]; move: [from: number, to: number] }>()

const { t } = useT()
const types = typeLabels(t)
const list = ref<HTMLElement | null>(null)
const said = ref('')

function move(from: number, to: number) {
  if (from === to || to < 0 || to >= props.fields.length) return
  const { name } = props.fields[from]!
  emit('move', from, to)
  said.value = t('{name} is number {n} of {total}', { name, n: to + 1, total: props.fields.length })
}

async function onKey(i: number, e: KeyboardEvent) {
  const by = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0
  if (!by) return
  e.preventDefault()
  const { key } = props.fields[i]!
  move(i, i + by)
  // The row may be drawn anew at its new place; the grip keeps the focus.
  await nextTick()
  list.value?.querySelector<HTMLElement>(`[data-grip="${key}"]`)?.focus()
}

const from = ref<number | null>(null)
// The gap a drop goes into: above the row with this index.
const gap = ref<number | null>(null)
function onDragStart(i: number, e: DragEvent) {
  from.value = i
  e.dataTransfer?.setData('text/plain', props.fields[i]!.name)
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
}
function onDragOver(i: number, e: DragEvent) {
  if (from.value === null) return
  e.preventDefault()
  const box = (e.currentTarget as HTMLElement).getBoundingClientRect()
  gap.value = e.clientY > box.top + box.height / 2 ? i + 1 : i
}
function onDrop() {
  if (from.value !== null && gap.value !== null) move(from.value, gap.value > from.value ? gap.value - 1 : gap.value)
  onDragEnd()
}
function onDragEnd() {
  from.value = null
  gap.value = null
}
</script>

<template>
  <div>
    <ul ref="list" class="fl" :aria-label="t('Fields')" @drop.prevent="onDrop">
      <li
        v-for="(f, i) in fields"
        :key="f.key"
        class="fl__row"
        :class="{ 'fl__row--on': f.key === selected, 'fl__row--above': from !== null && gap === i, 'fl__row--below': from !== null && gap === i + 1 && i === fields.length - 1 }"
        :draggable="canEdit"
        @dragstart="onDragStart(i, $event)"
        @dragover="onDragOver(i, $event)"
        @dragend="onDragEnd"
      >
        <button
          v-if="canEdit"
          type="button"
          class="fl__grip"
          :data-grip="f.key"
          :aria-label="t('Move {name}, use the arrow keys', { name: f.name })"
          :title="t('Drag, or use the arrow keys')"
          @keydown="onKey(i, $event)"
        >
          <GTIcon name="menu" size="sm" aria-hidden="true" />
        </button>
        <button type="button" class="fl__open" :aria-current="f.key === selected ? 'true' : undefined" @click="emit('select', f.key)">
          <span class="fl__name">{{ f.name }}</span>{{ ' ' }}
          <span class="fl__type">{{ types[f.type] ?? f.type }}</span>
        </button>
      </li>
    </ul>
    <p class="sr-only" role="status">{{ said }}</p>
  </div>
</template>

<style scoped>
.fl {
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
}
.fl:empty {
  display: none;
}
.fl__row {
  display: flex;
  margin: 0;
  align-items: center;
  min-height: 36px;
  color: var(--rz-text);
}
.fl__row + .fl__row {
  border-top: 1px solid var(--rz-border);
}
.fl__row:hover {
  background: var(--rz-bg-subtle);
}
.fl__row--on,
.fl__row--on:hover {
  background: var(--rz-selection-soft);
  color: var(--rz-ink);
}
.fl__row--above {
  box-shadow: inset 0 2px 0 var(--rz-ink);
}
.fl__row--below {
  box-shadow: inset 0 -2px 0 var(--rz-ink);
}
.fl__grip,
.fl__open {
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  cursor: pointer;
}
.fl__grip {
  display: flex;
  align-items: center;
  align-self: stretch;
  padding: 0 4px 0 12px;
  color: var(--rz-text-muted);
  cursor: grab;
}
.fl__open {
  flex: 1;
  min-width: 0;
  min-height: 36px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 12px 4px 8px;
  text-align: left;
}
.fl__grip:focus-visible,
.fl__open:focus-visible {
  outline: 2px solid var(--rz-focus);
  outline-offset: -2px;
}
.fl__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  font-family: var(--rz-font-mono);
  font-size: 0.92em;
}
.fl__type {
  color: var(--rz-text-muted);
  font-size: 0.87em;
}
.fl__row--on .fl__type,
.fl__row--on .fl__grip {
  color: inherit;
}
</style>
