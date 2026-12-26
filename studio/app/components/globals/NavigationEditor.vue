<script setup lang="ts">
// The items of one navigation (US-R153, US-R154): a table with the label and
// what each item links to, moved by the grip or with Move up / Move down in the
// row's menu, and a dialog to add or edit one. Items link to pages by id, so a
// renamed page keeps its place. The items are the draft's: Save and Publish are
// the window's, as for any field.
import {
  GTAlert,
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
import NavigationLink from '~/components/globals/NavigationLink.vue'
import { useRowMoves } from '~/composables/useRowMoves'
import { linkView, moveItem, newKey, validAddress, type LinkKind, type LinkView, type NavItem, type PageChoice } from '~/utils/globals'
import { movedText } from '~/utils/grundtoneTexts'
import { track } from '~/utils/telemetry'

const props = defineProps<{ name: string; items: NavItem[]; canEdit: boolean }>()
const emit = defineEmits<{ 'update:items': [NavItem[]] }>()

const { t } = useT()
const { editor } = useResonans()

const pages = ref<PageChoice[]>([])
onMounted(async () => {
  pages.value = await editor
    .tree()
    .then((docs) => docs.map((d) => ({ id: d.id, title: d.title || d.slug, slug: d.slug, status: d.status })))
    .catch(() => [])
})

// The table's rows, by column; `index` is the item's place, for its menu.
const rows = computed(() => props.items.map((it, index) => ({ key: it._key, label: it.label, link: linkView(it, pages.value), index })))
const columns = computed<TableColumn[]>(() => [
  { key: 'label', label: t('Label') },
  { key: 'link', label: t('Links to') },
  ...(props.canEdit ? [{ key: 'index', label: t('Actions'), width: '40px' }] : []),
])

function setItems(next: NavItem[]) {
  emit('update:items', next)
}

// --- add and edit ------------------------------------------------------------
const form = reactive({
  open: false,
  index: -1,
  label: '',
  kind: 'page' as LinkKind,
  page: '',
  url: '',
  newTab: false,
  tried: false,
})

function startAdd() {
  Object.assign(form, { open: true, index: -1, label: '', kind: 'page', page: '', url: '', newTab: false, tried: false })
}
function startEdit(i: number) {
  const it = props.items[i]!
  Object.assign(form, {
    open: true,
    index: i,
    label: it.label,
    kind: it.link.kind,
    page: it.link.kind === 'page' ? it.link.target : '',
    url: it.link.kind === 'url' ? it.link.target : '',
    newTab: !!it.link.newTab,
    tried: false,
  })
}

const labelError = computed(() => (form.tried && !form.label.trim() ? t('Give the item a label.') : ''))
const pageError = computed(() => (form.tried && form.kind === 'page' && !form.page ? t('Choose a page.') : ''))
const urlError = computed(() =>
  form.tried && form.kind === 'url' && !validAddress(form.url) ? t('Enter a web address that starts with https://') : '',
)

function saveItem() {
  form.tried = true
  if (labelError.value || pageError.value || urlError.value) return
  const link: NavItem['link'] = { kind: form.kind, target: form.kind === 'page' ? form.page : form.url.trim() }
  if (form.newTab) link.newTab = true
  const next = props.items.slice()
  if (form.index < 0) {
    next.push({ _key: newKey(props.items), label: form.label.trim(), link })
    track('navigation.item_added', { component: props.name, items: next.length })
  } else {
    next[form.index] = { ...next[form.index]!, label: form.label.trim(), link }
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

const { said, moveItems, onMoveItem, grips } = useRowMoves(() => props.items.length, move)
const menu = (i: number): OverflowMenuItem[] => [
  { label: t('Edit'), value: 'edit' },
  ...moveItems(i),
  { label: t('Remove'), value: 'remove', danger: true },
]
function onMenu(i: number, item: OverflowMenuItem) {
  if (item.value === 'edit') startEdit(i)
  else if (item.value === 'remove') remove(i)
  else void onMoveItem(i, props.items[i]!.label, item)
}
</script>

<template>
  <GTStack gap="md" class="ne">
    <GTTable
      v-if="items.length"
      class="ne__box"
      :class="{ 'ne__box--menus': canEdit }"
      :columns="columns"
      :rows="rows"
      row-key="key"
      :reorderable="canEdit"
      hide-moves
      v-bind="grips"
      :caption="t('Items of {name}', { name })"
      :order-label="t('Move')"
      :handle-label="t('Drag, or use the arrow keys')"
      :announce-move="movedText(t)"
      @reorder="({ from, to }) => move(from, to)"
    >
      <template #cell-link="{ value }"><NavigationLink :view="value as LinkView" /></template>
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

    <p class="sr-only" role="status">{{ said }}</p>

    <button v-if="canEdit" type="button" class="ne__addrow" @click="startAdd"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('Add item') }}</button>

    <GTModal v-model:open="form.open" :title="form.index < 0 ? t('Add item') : t('Edit item')">
      <GTStack as="form" @submit.prevent="saveItem">
        <GTInput v-model="form.label" :label="t('Label')" name="label" block required :error-text="labelError" />
        <fieldset class="ne__kind">
          <legend>{{ t('Links to') }}</legend>
          <label><input v-model="form.kind" type="radio" name="kind" value="page" /> {{ t('A page') }}</label>
          <label><input v-model="form.kind" type="radio" name="kind" value="url" /> {{ t('A web address') }}</label>
        </fieldset>
        <div v-if="form.kind === 'page'" class="rz-field">
          <label class="rz-field__label" for="ne-page">{{ t('Page') }}</label>
          <select id="ne-page" v-model="form.page" class="rz-input" :aria-invalid="!!pageError">
            <option value="">{{ t('Choose a page') }}</option>
            <option v-for="p in pages" :key="p.id" :value="p.id">{{ p.title }} · /{{ p.slug }}</option>
          </select>
          <p v-if="pageError" class="rz-field__hint ne__error">{{ pageError }}</p>
        </div>
        <GTInput v-else v-model="form.url" :label="t('Web address')" name="url" type="url" block required :error-text="urlError" />
        <label class="ne__newtab"><input v-model="form.newTab" type="checkbox" /> {{ t('Open in a new tab') }}</label>
        <GTAlert v-if="form.kind === 'page'" variant="info">{{ t('Items link to pages, so a renamed page keeps its place in the menu') }}</GTAlert>
      </GTStack>
      <template #footer>
        <GTButton variant="outlined" @click="form.open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" @click="saveItem">{{ form.index < 0 ? t('Add') : t('Done') }}</GTButton>
      </template>
    </GTModal>
  </GTStack>
</template>

<style scoped>
.ne__box {
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
}
/* A row's menu opens past the edge of the table. On a narrow screen the table
   may be wider than its box, and scrolls in it instead. */
@media (min-width: 48rem) {
  .ne__box {
    overflow: visible;
  }
}
.ne__box :deep(th) {
  color: var(--rz-text);
  text-transform: none;
  letter-spacing: normal;
}
/* The column of menus has its name for screen readers only. */
.ne__box--menus :deep(th:last-child) {
  font-size: 0;
}
.ne__box--menus :deep(td:last-child) {
  text-align: right;
}
.ne__addrow {
  width: 100%;
  height: 36px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border: 1px dashed var(--rz-border);
  border-radius: var(--rz-radius-sm);
  background: none;
  color: var(--rz-text-muted);
  font: inherit;
  cursor: pointer;
}
.ne__addrow:hover {
  border-color: var(--rz-ink);
  color: var(--rz-text);
}
.ne__kind {
  border: 0;
  margin: 0;
  padding: 0;
  display: flex;
  gap: var(--space-md, 16px);
}
.ne__kind legend {
  font-weight: 500;
  margin-bottom: var(--space-xs, 6px);
}
.ne__newtab {
  display: flex;
  gap: 8px;
  align-items: center;
}
.ne__error {
  color: var(--rz-danger);
}
</style>
