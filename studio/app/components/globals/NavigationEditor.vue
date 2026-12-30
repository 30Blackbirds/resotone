<script setup lang="ts">
// The items of one navigation (US-R153, US-R154): a table with the label and
// what each item links to, moved by the grip or with Move up / Move down in the
// row's menu, and a dialog to add or edit one. Items link to pages by id, so a
// renamed page keeps its place. The items are the draft's: Save and Publish are
// the window's, as for any field.
import {
  GTButton,
  GTEmptyState,
  GTIcon,
  GTInput,
  GTModal,
  GTOverflowMenu,
  GTStack,
  GTTable,
} from '@grundtone/vue'
import type { OverflowMenuItem, TableColumn } from '@grundtone/vue'
import LinkField from '~/components/editor/LinkField.vue'
import NavigationLink from '~/components/globals/NavigationLink.vue'
import type { Field } from '~/composables/useResonans'
import { useTargets } from '~/composables/useTargets'
import { moveItem, newKey, validAddress, type NavItem } from '~/utils/globals'
import { movedText, moveItems } from '~/utils/grundtoneTexts'
import { track } from '~/utils/telemetry'

const props = defineProps<{ name: string; items: NavItem[]; canEdit: boolean }>()
const emit = defineEmits<{ 'update:items': [NavItem[]] }>()

const { t } = useT()
// The pages of the table and of the item's dialog, each read once.
useTargets()

// The table's rows, by column; `index` is the item's place, for its menu.
const rows = computed(() => props.items.map((it, index) => ({ key: it._key, label: it.label, link: it.link, index })))
const columns = computed<TableColumn[]>(() => [
  { key: 'label', label: t('Label') },
  { key: 'link', label: t('Links to') },
  ...(props.canEdit ? [{ key: 'index', label: t('Actions'), labelHidden: true, width: '40px' }] : []),
])

function setItems(next: NavItem[]) {
  emit('update:items', next)
}

// --- add and edit ------------------------------------------------------------
/** What an item links to, chosen with the field a page's links have. */
const LINK: Field = { name: 'link', type: 'link', linkKinds: ['page', 'url'], newTab: true }
const linkLabelId = useId()
const linkErrorId = useId()
const form = reactive({ open: false, index: -1, label: '', link: undefined as NavItem['link'] | undefined, tried: false })

function startAdd() {
  Object.assign(form, { open: true, index: -1, label: '', link: undefined, tried: false })
}
function startEdit(i: number) {
  const { label, link } = props.items[i]!
  Object.assign(form, { open: true, index: i, label, link, tried: false })
}

const labelError = computed(() => (form.tried && !form.label.trim() ? t('Give the item a label.') : ''))
const linkError = computed(() => {
  if (!form.tried) return ''
  if (!form.link?.target) return t('Choose a page or a web address.')
  return form.link.kind === 'url' && !validAddress(form.link.target) ? t('Enter a web address that starts with https://') : ''
})

function saveItem() {
  form.tried = true
  if (labelError.value || linkError.value) return
  const changed = { label: form.label.trim(), link: form.link! }
  const next = props.items.slice()
  if (form.index < 0) {
    next.push({ _key: newKey(props.items), ...changed })
    track('navigation.item_added', { component: props.name, items: next.length })
  } else {
    next[form.index] = { ...next[form.index]!, ...changed }
  }
  setItems(next)
  form.open = false
}

function remove(i: number) {
  const next = props.items.filter((_, j) => j !== i)
  setItems(next)
  track('navigation.item_removed', { component: props.name, items: next.length })
}

function move(from: number, to: number) {
  const next = moveItem(props.items, from, to)
  if (next === props.items) return
  setItems(next)
  track('navigation.reordered', { component: props.name, items: next.length })
}

const table = useTemplateRef<{ move: (from: number, to: number) => void }>('table')
const menu = (i: number): OverflowMenuItem[] => [
  { label: t('Edit'), value: 'edit' },
  ...moveItems(t, i, props.items.length),
  { label: t('Remove'), value: 'remove', danger: true },
]
function onMenu(i: number, item: OverflowMenuItem) {
  if (item.value === 'edit') startEdit(i)
  else if (item.value === 'remove') remove(i)
  else table.value?.move(i, item.value === 'up' ? i - 1 : i + 1)
}
</script>

<template>
  <div class="ne" :class="{ 'ne--menus': canEdit }">
    <GTTable
      v-if="items.length"
      ref="table"
      density="compact"
      :columns="columns"
      :rows="rows"
      row-key="key"
      :reorderable="canEdit"
      hide-moves
      arrow-keys
      :caption="t('Items of {name}', { name })"
      :order-label="t('Move')"
      :handle-label="t('Drag, or use the arrow keys')"
      :announce-move="movedText(t)"
      @reorder="({ from, to }) => move(from, to)"
    >
      <template #cell-link="{ value }"><NavigationLink :link="value as NavItem['link']" /></template>
      <template #cell-index="{ value }">
        <GTOverflowMenu
          :items="menu(value as number)"
          align="right"
          :aria-label="t('Actions for {name}', { name: items[value as number]!.label })"
          @select="onMenu(value as number, $event)"
        />
      </template>
    </GTTable>
    <GTEmptyState v-else :heading-level="3" :title="t('No items yet')" :text="t('Add the pages and addresses this navigation links to.')" />

    <button v-if="canEdit" type="button" class="rz-addrow ne__add" @click="startAdd"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('Add item') }}</button>

    <GTModal v-model:open="form.open" :title="form.index < 0 ? t('Add item') : t('Edit item')">
      <GTStack as="form" @submit.prevent="saveItem">
        <GTInput v-model="form.label" :label="t('Label')" name="label" block required :error-text="labelError" />
        <div class="rz-field" role="group" :aria-labelledby="linkLabelId" :aria-describedby="linkError ? linkErrorId : undefined">
          <span :id="linkLabelId" class="rz-field__label">{{ t('Links to') }}</span>
          <LinkField v-model="form.link" :field="LINK" :name="t('Links to')" :gone="t('Choose another page. The site leaves this item out until then.')" />
          <p v-if="linkError" :id="linkErrorId" class="rz-field__hint ne__error" role="alert">{{ linkError }}</p>
        </div>
      </GTStack>
      <template #footer>
        <GTButton variant="outlined" @click="form.open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" @click="saveItem">{{ form.index < 0 ? t('Add') : t('Done') }}</GTButton>
      </template>
    </GTModal>
  </div>
</template>

<style scoped>
.ne {
  overflow-x: auto;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
}
/* A row's menu opens past the edge of the table. On a narrow screen the table
   may be wider than its box, and scrolls in it instead. */
@media (min-width: 48rem) {
  .ne,
  .ne :deep(.table-wrapper) {
    overflow: visible;
  }
}
.ne :deep(th) {
  background: var(--rz-surface-2);
  color: var(--rz-text-muted);
  font-size: 12px;
  text-transform: none;
  letter-spacing: normal;
}
.ne :deep(td) {
  font-size: 14px;
}
/* Room for what the item links to, with its menu in view. */
@media (max-width: 47.99rem) {
  .ne :deep(:is(th, td)) {
    padding-inline: 6px;
  }
}
.ne--menus :deep(td:last-child) {
  text-align: right;
}
.ne__add {
  width: calc(100% - 32px);
  margin: 8px 16px 16px;
}
.ne__error {
  color: var(--rz-danger);
}
</style>
