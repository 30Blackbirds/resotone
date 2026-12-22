<script setup lang="ts">
// The items of one navigation (US-R153, US-R154): a table with the label and
// what each item links to, moved by dragging or with Move up / Move down, and
// a dialog to add or edit one. Items link to pages by id, so a renamed page
// keeps its place. The items are the draft's: Save and Publish are the
// window's, as for any field.
import {
  GTAlert,
  GTButton,
  GTEmptyState,
  GTIcon,
  GTInput,
  GTModal,
  GTOverflowMenu,
  GTStack,
} from '@grundtone/vue'
import type { OverflowMenuItem } from '@grundtone/vue'
import { linkView, moveItem, newKey, validAddress, type LinkKind, type NavItem, type PageChoice } from '~/utils/globals'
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

const rows = computed(() => props.items.map((it) => ({ it, view: linkView(it, pages.value) })))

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

const menu = (i: number): OverflowMenuItem[] => [
  { label: t('Edit'), value: 'edit' },
  { label: t('Move up'), value: 'up', disabled: i === 0 },
  { label: t('Move down'), value: 'down', disabled: i === props.items.length - 1 },
  { label: t('Remove'), value: 'remove', danger: true },
]
function onMenu(i: number, item: OverflowMenuItem) {
  if (item.value === 'edit') startEdit(i)
  else if (item.value === 'up') move(i, i - 1)
  else if (item.value === 'down') move(i, i + 1)
  else if (item.value === 'remove') remove(i)
}

// --- dragging -----------------------------------------------------------------
// TODO(grundtone): a reorderable table with drag and keyboard moves; until it
// ships, rows are dragged natively and moved with the row's menu.
const dragFrom = ref<number | null>(null)
const dragOver = ref<number | null>(null)
function onDragStart(i: number, e: DragEvent) {
  dragFrom.value = i
  e.dataTransfer?.setData('text/plain', String(i))
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'move'
}
function onDrop(i: number) {
  if (dragFrom.value !== null) move(dragFrom.value, i)
  dragFrom.value = null
  dragOver.value = null
}
</script>

<template>
  <GTStack gap="md" class="ne">
    <div v-if="items.length" class="table-wrapper ne__box">
      <table class="table ne__table">
        <caption class="sr-only">{{ t('Items of {name}', { name }) }}</caption>
        <thead>
          <tr>
            <th scope="col" class="ne__grip"><span class="sr-only">{{ t('Move') }}</span></th>
            <th scope="col">{{ t('Label') }}</th>
            <th scope="col">{{ t('Links to') }}</th>
            <th scope="col" class="ne__more"><span class="sr-only">{{ t('Actions') }}</span></th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="({ it, view }, i) in rows"
            :key="it._key"
            :draggable="canEdit"
            :class="{ 'ne__row--over': dragOver === i && dragFrom !== i }"
            :data-item="it.label"
            @dragstart="onDragStart(i, $event)"
            @dragover.prevent="dragOver = i"
            @dragleave="dragOver = null"
            @drop.prevent="onDrop(i)"
            @dragend="dragFrom = null; dragOver = null"
          >
            <!-- TODO(grundtone): a grip icon; "menu" stands in until it ships. -->
            <td class="ne__grip" aria-hidden="true"><GTIcon v-if="canEdit" name="menu" size="sm" /></td>
            <td>{{ it.label }}</td>
            <td>
              <span v-if="view.kind === 'url'" class="ne__link">
                <span class="ne__mono">{{ view.url }}</span>
                <span class="ne__muted">{{ t('external') }}</span>
              </span>
              <span v-else-if="view.kind === 'page'" class="ne__link">
                <GTIcon name="file" size="sm" aria-hidden="true" />
                {{ view.title }}
                <span class="ne__mono ne__muted">/{{ view.slug }}</span>
                <span v-if="!view.published" class="ne__flag">{{ t('page is not published') }}</span>
              </span>
              <span v-else class="ne__flag">{{ t('page is gone') }}</span>
            </td>
            <td class="ne__more">
              <GTOverflowMenu
                v-if="canEdit"
                :items="menu(i)"
                align="right"
                :aria-label="t('Actions for {name}', { name: it.label })"
                @select="onMenu(i, $event)"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <GTEmptyState v-else :heading-level="3" :title="t('No items yet')" :text="t('Add the pages and addresses this navigation links to.')" />

    <button v-if="canEdit" type="button" class="ne__addrow" @click="startAdd"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('Add item') }}</button>

    <GTModal v-model:open="form.open" :title="form.index < 0 ? t('Add item') : t('Edit item')" :close-label="t('Close')">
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
.ne__table {
  width: 100%;
  margin: 0;
}
.ne__table th {
  color: var(--rz-text);
  text-transform: none;
  letter-spacing: normal;
}
.ne__grip,
.ne__more {
  width: 40px;
  color: var(--rz-text-muted);
}
.ne__more {
  text-align: right;
}
tr[draggable='true'] .ne__grip {
  cursor: grab;
}
.ne__row--over td {
  box-shadow: inset 0 2px 0 var(--rz-ink);
}
.ne__link {
  display: inline-flex;
  align-items: center;
  gap: var(--space-xs, 6px);
  flex-wrap: wrap;
}
.ne__mono {
  font-family: var(--rz-font-mono);
  font-size: 0.92em;
}
.ne__muted {
  color: var(--rz-text-muted);
}
.ne__flag {
  color: var(--rz-danger);
  font-size: 0.92em;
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
