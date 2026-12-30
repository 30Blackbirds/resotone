<script setup lang="ts">
// The choices typed on an Option field (US-R231): a value and a name in each of
// the project's languages, in the order editors see them. Documents store the
// value, so one they use is not a box to type in; it can only be removed, and
// saving asks first.
import { GTIcon, GTIconButton, GTSortableList } from '@grundtone/vue'
import { useComponents, type ChoiceUse } from '~/composables/useComponents'
import type { Field } from '~/composables/useResonans'
import { fromRows, newRow, toRows, type ChoiceRow } from '~/utils/choices'
import type { DraftField } from '~/utils/componentDraft'
import type { ModelComponent } from '~/utils/components'
import { movedText } from '~/utils/grundtoneTexts'
import { moveItem } from '~/utils/globals'

const props = defineProps<{
  field: DraftField
  /** The component as it is saved. */
  component: ModelComponent
  languages: readonly string[]
  /** The language that is shown where another has no name. */
  main: string
  canEdit: boolean
  errorText?: string
}>()
const emit = defineEmits<{ change: [change: Partial<Field>] }>()
const { t } = useT()
const api = useComponents()

const saved = computed(() => {
  const f = props.component.fields.find((x) => x.name === props.field.was && !x.removed)
  return f?.type === 'enum' && !f.list ? f : undefined
})

// Which values documents use. Until that is known, every saved one may be.
const used = shallowRef<ChoiceUse[] | null>(null)
let asked = 0
watch(
  () => [props.component.id, props.component.version, saved.value?.name] as const,
  async ([id, , name]) => {
    const mine = ++asked
    used.value = null
    const found = name ? await api.choicesInUse(id, name).catch(() => null) : []
    if (mine === asked) used.value = found
  },
  { immediate: true },
)
const fixed = (row: ChoiceRow) => !!row.was && (!used.value || used.value.some((u) => u.value === row.was))

// The rows are kept as typed: one with nothing in it yet is no choice of the
// field. They are made again when the field is another, or was changed by
// something else than typing here.
const rows = ref<ChoiceRow[]>([])
const same = (f: Pick<Field, 'options' | 'optionNames'>) => JSON.stringify([f.options ?? [], f.optionNames ?? {}])
watch(
  () => [props.field.key, same(props.field), props.component.version] as const,
  ([key, now, version], before) => {
    if (before && before[0] === key && before[2] === version && now === same(fromRows(rows.value))) return
    rows.value = toRows(props.field, saved.value?.options ?? [])
  },
  { immediate: true },
)
function set(next: ChoiceRow[]) {
  rows.value = next
  emit('change', fromRows(next))
}
const edit = (key: string, change: Partial<ChoiceRow>) => set(rows.value.map((r) => (r.key === key ? { ...r, ...change } : r)))
const rename = (row: ChoiceRow, locale: string, name: string) => edit(row.key, { names: { ...row.names, [locale]: name } })

const root = useTemplateRef<HTMLElement>('root')
async function add() {
  rows.value = [...rows.value, newRow()]
  await nextTick()
  root.value?.querySelector<HTMLInputElement>('li:last-child input')?.focus()
}
async function remove(i: number) {
  set(rows.value.filter((_, j) => j !== i))
  // The button that had the focus is gone.
  await nextTick()
  root.value?.querySelector<HTMLElement>('.rz-addrow')?.focus()
}
const called = (row: ChoiceRow) => row.value || t('New choice')
/** With many languages a row of boxes is too narrow to read. */
const cards = computed(() => props.languages.length > 3)
const placeholder = (row: ChoiceRow, locale: string) => (locale === props.main ? row.value : row.names[props.main] || row.value)
const text = (e: Event) => (e.target as HTMLInputElement).value
</script>

<template>
  <div ref="root" class="cr" :class="{ 'cr--cards': cards }" role="group" :aria-label="t('Choices')" :style="{ '--languages': languages.length }">
    <p class="cr__label" aria-hidden="true">{{ t('Choices') }}</p>
    <div v-if="rows.length" class="cr__head" aria-hidden="true">
      <span>{{ t('Value') }}</span>
      <span v-for="l in languages" :key="l">{{ t('Name ({language})', { language: l }) }}</span>
    </div>
    <GTSortableList
      v-if="rows.length"
      :items="rows"
      item-key="key"
      :item-text="called"
      :disabled="!canEdit"
      hide-disabled
      hide-moves
      arrow-keys
      :aria-label="t('Choices')"
      :handle-label="t('Drag, or use the arrow keys')"
      :announce="movedText(t)"
      @reorder="({ from, to }) => set(moveItem(rows, from, to))"
    >
      <template #item="{ item }">
        <div class="cr__row" role="group" :aria-label="called(item)">
          <code v-if="fixed(item)" class="cr__value">{{ item.value }}</code>
          <label v-else class="cr__cell">
            <span class="cr__name">{{ t('Value') }}</span>
            <input class="rz-input cr__mono" name="choice-value" type="text" autocomplete="off" spellcheck="false" :disabled="!canEdit" :value="item.value" @input="edit(item.key, { value: text($event) })" />
          </label>
          <label v-for="l in languages" :key="l" class="cr__cell">
            <span class="cr__name">{{ t('Name ({language})', { language: l }) }}</span>
            <input class="rz-input" name="choice-name" type="text" autocomplete="off" maxlength="200" :lang="l" :disabled="!canEdit" :placeholder="placeholder(item, l)" :value="item.names[l] ?? ''" @input="rename(item, l, text($event))" />
          </label>
        </div>
      </template>
      <template v-if="canEdit" #actions="{ item, index }">
        <GTIconButton icon="close" variant="unstyled" size="sm" :label="t('Remove {name}', { name: called(item) })" @click="remove(index)" />
      </template>
    </GTSortableList>
    <button v-if="canEdit" type="button" class="rz-addrow" @click="add"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('Add choice') }}</button>
    <p v-if="errorText" class="rz-field__hint cr__error" role="alert">{{ errorText }}</p>
    <p class="rz-field__hint">{{ t('Editors see the name. Documents store the value, which cannot be changed while documents use it. Without a name in a language, the main language is shown.') }}</p>
  </div>
</template>

<style scoped>
.cr {
  container-type: inline-size;
}
.cr__label {
  margin: 0 0 4px;
  font-weight: 500;
}
.cr__head,
.cr__row {
  display: grid;
  grid-template-columns: minmax(72px, 0.8fr) repeat(var(--languages), minmax(0, 1.5fr));
  gap: 8px;
  align-items: center;
}
.cr__head {
  padding: 0 40px 2px 32px;
  font-size: 13px;
  font-weight: 600;
}
.cr :deep(.gt-sortable-list__list) {
  border: 0;
  background: none;
}
.cr :deep(.gt-sortable-list__item) {
  gap: 4px;
  padding: 3px 0;
  border: 0;
}
.cr__value,
.cr__mono {
  font-family: var(--rz-font-mono);
  font-size: 0.92em;
}
.cr__value {
  overflow-wrap: anywhere;
}
.cr__cell {
  min-width: 0;
}
.cr__name {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}
.cr .rz-addrow {
  margin-top: 6px;
}
.cr__error {
  color: var(--rz-danger);
}
.cr--cards .cr__head {
  display: none;
}
.cr--cards .cr__row {
  grid-template-columns: minmax(0, 1fr);
}
.cr--cards :deep(.gt-sortable-list__item) {
  align-items: start;
  margin-bottom: 8px;
  padding: 10px 8px;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius);
}
.cr--cards .cr__cell {
  display: grid;
  grid-template-columns: 64px minmax(0, 1fr);
  gap: 8px;
  align-items: center;
}
.cr--cards .cr__name {
  position: static;
  width: auto;
  height: auto;
  clip-path: none;
  font-size: 12px;
}
.cr--cards .rz-input {
  padding-inline: 8px;
}
@container (max-width: 440px) {
  .cr__head {
    display: none;
  }
  .cr__row {
    grid-template-columns: minmax(0, 1fr);
  }
  .cr :deep(.gt-sortable-list__item) {
    align-items: start;
    margin-bottom: 8px;
    padding: 10px 8px;
    border: 1px solid var(--rz-border);
    border-radius: var(--rz-radius);
  }
  .cr__cell {
    display: grid;
    grid-template-columns: 64px minmax(0, 1fr);
    gap: 8px;
    align-items: center;
  }
  .cr__name {
    position: static;
    width: auto;
    height: auto;
    clip-path: none;
    font-size: 12px;
  }
  .cr .rz-input {
    padding-inline: 8px;
  }
}
</style>
