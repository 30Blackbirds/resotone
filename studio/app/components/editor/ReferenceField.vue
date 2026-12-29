<script setup lang="ts">
// A Reference to a document (US-R236): one document, or several in order, of
// the types the field takes. Stored as the document's id, or a list of them.
import { GTButton, GTOverflowMenu, GTSortableList } from '@grundtone/vue'
import TargetPicker from '~/components/editor/TargetPicker.vue'
import TargetRow from '~/components/editor/TargetRow.vue'
import type { Field } from '~/composables/useResonans'
import { usePicking } from '~/composables/usePicking'
import { useTargets } from '~/composables/useTargets'
import { rowsOf } from '~/utils/editor/rowKeys'
import { refsOf, targetWords } from '~/utils/editor/targets'
import { movedText, moveItems } from '~/utils/grundtoneTexts'
import { tabLabel } from '~/utils/names'

const props = defineProps<{ field: Field; name: string; modelValue: unknown; readonly?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [string | string[] | undefined] }>()

const { t } = useT()
const targets = useTargets()

// One that was stored while the field took several, or the other way round, is
// shown too, and is stored in the field's own form with the next change.
const ids = computed(() => [props.modelValue].flat().filter((id): id is string => typeof id === 'string' && !!id))
const types = computed(() => refsOf(props.field))
const typeNames = computed(() => types.value.map(tabLabel))
const rows = computed(() => rowsOf(ids.value, (id) => id).map((r) => ({ ...r, words: targetWords(t, targets.get(r.id), types.value) })))

const root = useTemplateRef<HTMLElement>('root')
const list = useTemplateRef<{ move: (from: number, to: number) => void }>('list')
/** The place being chosen for: a row's, or the one after the last. */
const { picking, close } = usePicking<number>(root)

const store = (next: string[]) => emit('update:modelValue', props.field.multiple ? next : next[0])
function choose(_kind: string, id: string) {
  const at = picking.value!
  const added = at === ids.value.length
  store([...ids.value.slice(0, at), id, ...ids.value.slice(at + 1)])
  // After one more, the cursor is back on the button that adds, if it is there.
  void close(added ? at + 1 : at)
}
function clear(i: number) {
  store(ids.value.filter((_, j) => j !== i))
  void close(i)
}
const full = computed(() => !props.field.multiple && ids.value.length > 0)
const one = computed(() => (typeNames.value.length === 1 ? typeNames.value[0]! : ''))
const addText = computed(() => {
  if (props.field.multiple) return one.value ? t('Add {type}', { type: one.value }) : t('Add a document')
  return one.value ? t('Choose {type}', { type: one.value }) : t('Choose a document')
})
</script>

<template>
  <div ref="root" class="rf">
    <!-- A single one gives way to the picker; several stay in sight above it. -->
    <GTSortableList
      v-if="field.multiple && rows.length"
      ref="list"
      class="rf__list"
      :items="rows"
      item-key="key"
      :item-text="(row) => row.words.title"
      hide-moves
      arrow-keys
      hide-disabled
      :disabled="readonly || rows.length < 2"
      :aria-label="name"
      :handle-label="t('Drag, or use the arrow keys')"
      :announce="movedText(t)"
      @reorder="({ items }) => store(items.map((row) => row.id))"
    >
      <template #item="{ item, index }">
        <TargetRow plain :words="item.words" :name="name" :readonly="readonly" @change="picking = index" @clear="clear(index)" />
      </template>
      <template v-if="!readonly && rows.length > 1" #actions="{ item, index }">
        <GTOverflowMenu
          :items="moveItems(t, index, rows.length)"
          :aria-label="t('Actions for {name}', { name: item.words.title })"
          @select="list?.move(index, $event.value === 'up' ? index - 1 : index + 1)"
        />
      </template>
    </GTSortableList>
    <TargetRow v-for="(row, i) in field.multiple || picking !== null ? [] : rows" :key="row.key" :words="row.words" :name="name" :readonly="readonly" @change="picking = i" @clear="clear(i)" />

    <TargetPicker
      v-if="picking !== null && !readonly"
      :kinds="['page']"
      :name="name"
      :types="types"
      :without="ids"
      :search-label="one ? t('Search {type}', { type: one }) : t('Search documents')"
      :note="one ? t('Only the type {type} can be chosen here', { type: one }) : t('Only these types can be chosen here: {types}', { types: typeNames.join(', ') })"
      @choose="choose"
      @cancel="close(picking!)"
    />
    <span v-else-if="readonly && !rows.length" class="rf__none">{{ t('Nothing chosen') }}</span>
    <GTButton type="button" v-else-if="!readonly && !full" class="rf__add" size="sm" variant="secondary" data-choose :aria-label="`${name}: ${addText}`" @click="picking = ids.length">{{ addText }}</GTButton>
  </div>
</template>

<style scoped>
.rf {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.rf__none {
  color: var(--rz-text-muted);
}
.rf__add {
  align-self: flex-start;
}
</style>
