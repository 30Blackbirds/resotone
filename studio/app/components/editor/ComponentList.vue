<script setup lang="ts">
// The components in a field (US-R115, US-R117): a row for each, which selects
// it, and Add component, which offers what the field allows. A single-component
// field is the same list with one row. What it may not do it says instead.
import { GTButton, GTIcon, GTModal } from '@grundtone/vue'
import { COMPONENT_EDITOR } from '~/composables/useComponentEditor'
import { fieldLabel } from '~/utils/components'
import type { Field } from '~/composables/useResonans'

const props = defineProps<{
  field: Field
  /** Where the field is in the document's body. */
  path: string
  labelledBy: string
}>()

const { t } = useT()
const editor = inject(COMPONENT_EDITOR)!

const slot = computed(() => ({ field: props.field, path: props.path }))
const rows = computed(() => editor.places.value.filter((p) => p.slot.path === props.path))
const offer = computed(() => editor.offer(slot.value))
const known = (type: string) => editor.components.value.some((c) => c.name === type)

const choosing = ref(false)
/** The field's label inside a sentence; a label that is an abbreviation stays. */
const fieldInText = computed(() => {
  const label = fieldLabel(props.field)
  return /^\p{Lu}\p{Lu}/u.test(label) ? label : label.charAt(0).toLowerCase() + label.slice(1)
})
function add(type: string) {
  choosing.value = false
  editor.add(slot.value, type)
}
</script>

<template>
  <div class="cl">
    <ul v-if="rows.length" class="cl__rows" :aria-labelledby="labelledBy">
      <li v-for="p in rows" :key="p.key">
        <button type="button" class="cl__row" :aria-current="p.key === editor.selectedKey.value || undefined" @click="editor.select(p.key)">
          <GTIcon name="box" size="sm" />
          <span class="cl__name">{{ editor.line(p.component) }}</span>
          <span v-if="!known(p.component._type)" class="cl__unknown">{{ t('unknown component, not in the schema') }}</span>
        </button>
      </li>
    </ul>
    <template v-if="editor.canEdit.value">
      <button v-if="offer.names.length" type="button" class="rz-addrow" @click="choosing = true"><GTIcon name="plus" size="sm" />{{ t('Add component') }}</button>
      <p v-else class="rz-field__hint">{{ offer.why }}</p>
      <GTModal v-model:open="choosing" :title="t('Add component')">
        <p class="cl__allowed">{{ t('Allowed in {field}', { field: fieldInText }) }}</p>
        <div class="cl__choices">
          <GTButton v-for="name in offer.names" :key="name" variant="outlined" size="sm" raised @click="add(name)"><GTIcon name="box" size="sm" />{{ name }}</GTButton>
        </div>
        <template #footer>
          <GTButton variant="outlined" @click="choosing = false">{{ t('Cancel') }}</GTButton>
        </template>
      </GTModal>
    </template>
    <p v-else-if="!rows.length" class="rz-field__hint">{{ t('No components yet') }}</p>
  </div>
</template>

<style scoped>
.cl {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.cl__rows {
  margin: 0;
  padding: 0;
  list-style: none;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
  overflow: hidden;
}
.cl__rows > li + li {
  border-top: 1px solid var(--rz-border);
}
.cl__row {
  width: 100%;
  min-height: 36px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 12px;
  border: 0;
  background: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.cl__row:hover {
  background: var(--rz-surface-2);
}
.cl__row:focus-visible {
  outline-offset: -3px;
}
.cl__row[aria-current] {
  background: var(--rz-selection-soft);
  font-weight: 600;
}
.cl__name {
  flex: 1;
  line-height: 20px;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cl__unknown {
  font-size: 12px;
  font-weight: 400;
  color: var(--rz-text-muted);
}
.cl__allowed {
  margin: 0 0 12px;
  color: var(--rz-text-muted);
}
.cl__choices {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
