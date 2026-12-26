<script setup lang="ts">
// The fields of a component in the order editors see them (US-R215): dragged
// by the grip, moved with the arrow keys while the grip has focus, or with Move
// up and Move down in the row's menu. The order is the draft's until Save.
import { GTOverflowMenu, GTSortableList } from '@grundtone/vue'
import type { DraftField } from '~/utils/componentDraft'
import { typeLabels } from '~/utils/fieldOptions'
import { movedText } from '~/utils/grundtoneTexts'
import { useRowMoves } from '~/composables/useRowMoves'

const props = defineProps<{ fields: DraftField[]; selected: string; canEdit: boolean }>()
const emit = defineEmits<{ select: [key: string]; move: [from: number, to: number] }>()

const { t } = useT()
const types = computed(() => typeLabels(t))
const rows = computed(() => props.fields.map(({ key, name, type }) => ({ key, name, type: types.value[type] ?? type })))
const { said, moveItems, onMoveItem, grips } = useRowMoves(() => props.fields.length, (from, to) => emit('move', from, to))
</script>

<template>
  <div>
    <GTSortableList
      v-if="rows.length"
      class="fl"
      :items="rows"
      item-key="key"
      :selected="selected"
      :disabled="!canEdit"
      hide-moves
      v-bind="grips"
      :aria-label="t('Fields')"
      :handle-label="t('Drag, or use the arrow keys')"
      :announce="movedText(t)"
      @reorder="({ from, to }) => emit('move', from, to)"
    >
      <template #item="{ item, selected: on }">
        <button type="button" class="fl__open" :aria-current="on || undefined" @click="emit('select', item.key)">
          <span class="fl__name">{{ item.name }}</span>{{ ' ' }}
          <span class="fl__type">{{ item.type }}</span>
        </button>
      </template>
      <template v-if="canEdit && rows.length > 1" #actions="{ item, index }">
        <GTOverflowMenu :items="moveItems(index)" :aria-label="t('Actions for {name}', { name: item.name })" @select="onMoveItem(index, item.name, $event)" />
      </template>
    </GTSortableList>
    <p class="sr-only" role="status">{{ said }}</p>
  </div>
</template>

<style scoped>
.fl :deep(.gt-sortable-list__list) {
  border-radius: var(--rz-radius-sm);
}
.fl :deep(.gt-sortable-list__item) {
  gap: 0;
  min-height: 36px;
  padding: 0 4px;
}
.fl :deep(.gt-sortable-list__item:not(.gt-sortable-list__item--dragging):hover) {
  background: var(--rz-bg-subtle);
}
.fl :deep(.gt-sortable-list__item--selected:not(.gt-sortable-list__item--dragging)) {
  background: var(--rz-selection-soft);
  box-shadow: none;
  color: var(--rz-ink);
}
/* Who cannot move a field sees no grip. */
.fl :deep(.gt-sortable-list__handle:disabled) {
  display: none;
}
.fl__open {
  width: 100%;
  min-height: 36px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.fl__open:focus-visible {
  outline: 2px solid var(--rz-focus);
  outline-offset: -2px;
}
.fl__name {
  flex: 1 0 auto;
  max-width: 65%;
  overflow-wrap: anywhere;
  font-family: var(--rz-font-mono);
  font-size: 0.92em;
}
.fl__type {
  min-width: 0;
  margin-left: auto;
  text-align: right;
  color: var(--rz-text-muted);
  font-size: 0.87em;
}
.fl :deep(.gt-sortable-list__item--selected) :is(.fl__type, .gt-sortable-list__handle) {
  color: inherit;
}
</style>
