<script setup lang="ts">
// The Lists overlay (US-R250 to US-R258), self-contained so the shell can host
// it wherever it opens overlays: the lists, and the values of the open one. Each
// change has a dialog of its own beside this file.
//
// The API refuses rather than loses data: a list that a field uses cannot be
// deleted, and a value that documents use only after a question.
import { downloadBlob } from '@grundtone/utils'
import {
  GTAlert,
  GTButton,
  GTCluster,
  GTEmptyState,
  GTIcon,
  GTOverflowMenu,
  GTPagination,
  GTSearchField,
  GTSpinner,
  GTStack,
  GTTable,
  useToast,
} from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import type { OverflowMenuGroup, OverflowMenuItem } from '@grundtone/vue'
import DeleteValueDialog from '~/components/taxonomy/DeleteValueDialog.vue'
import FieldLink from '~/components/taxonomy/FieldLink.vue'
import ImportDialog from '~/components/taxonomy/ImportDialog.vue'
import ListDialog from '~/components/taxonomy/ListDialog.vue'
import ValueDialog from '~/components/taxonomy/ValueDialog.vue'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { entryName, PAGE_SIZE, refName, taxonomyRefusal, useLists } from '~/composables/useLists'
import type { EntryUse, FieldRef, List, ListEntry } from '~/composables/useLists'
import { defaultLabel } from '~/utils/components'
import { tabLabel } from '~/utils/names'

const props = withDefaults(
  // heading: false when the host's frame already titles it (the shell's overlay).
  defineProps<{ canEdit?: boolean; locale?: string; heading?: boolean; /** The name of the list to open first. */ first?: string }>(),
  { canEdit: true, locale: 'en', heading: true },
)

const { t } = useT()
const toast = useToast()
const api = useLists()
const { languages, main, load: loadLanguages } = useContentLanguages()
const refusal = (e: unknown) => taxonomyRefusal(t, e)

const lists = ref<List[]>([])
const loading = ref(true)
const loadError = ref('')
const current = ref<List | null>(null)
const usage = ref<FieldRef[]>([])
const entries = ref<ListEntry[]>([])
const total = ref(0)
const offset = ref(0)
const search = ref('')
const entriesLoading = ref(false)

async function loadLists() {
  loading.value = true
  loadError.value = ''
  try {
    lists.value = await api.lists()
    // A list is always open beside the names.
    const first = lists.value.find((l) => l.name === props.first) ?? lists.value[0]
    if (!current.value && first) void open(first)
  } catch (e) {
    loadError.value = refusal(e)
  } finally {
    loading.value = false
  }
}

async function open(list: List) {
  current.value = list
  search.value = ''
  offset.value = 0
  usage.value = []
  await Promise.all([loadEntries(), api.usage(list.name).then((u) => (usage.value = u)).catch(() => {})])
}

// The search runs while typing, so a slow answer may come after a newer one:
// `asked` drops it.
let asked = 0
async function loadEntries() {
  if (!current.value) return
  const mine = ++asked
  entriesLoading.value = true
  try {
    const page = await api.entries(current.value.name, { search: search.value, offset: offset.value })
    if (mine !== asked) return
    entries.value = page.entries
    total.value = page.total
  } catch (e) {
    if (mine === asked) toast.error(refusal(e))
  } finally {
    if (mine === asked) entriesLoading.value = false
  }
}

function runSearch(q: string) {
  search.value = q
  offset.value = 0
  loadEntries()
}

const page = computed({
  get: () => offset.value / PAGE_SIZE + 1,
  set: (n) => {
    offset.value = (n - 1) * PAGE_SIZE
    loadEntries()
  },
})

const entryColumns = computed(() => [
  { key: 'value', label: t('Value') },
  ...languages.value.map((l) => ({ key: `name_${l}`, label: t('Name ({lang})', { lang: l }) })),
  { key: 'actions', label: t('Actions'), width: 'var(--space-2xl)' },
])

const entryRows = computed(() =>
  entries.value.map((e) => ({
    ...e,
    ...Object.fromEntries(languages.value.map((l) => [`name_${l}`, e.names[l] ?? ''])),
  })),
)

// --- The list ------------------------------------------------------------------

const listDialog = reactive({ open: false, list: null as List | null })
const askList = (list: List | null) => Object.assign(listDialog, { open: true, list })

async function listSaved(saved: List) {
  const renamed = saved.id === current.value?.id
  if (renamed) current.value = saved
  await loadLists()
  if (!renamed) await open(saved)
}

const deleting = reactive({ open: false, list: null as List | null, busy: false })
async function deleteList() {
  const list = deleting.list!
  deleting.busy = true
  try {
    await api.remove(list.name)
    if (current.value?.id === list.id) current.value = null
    toast.success(t('List deleted'))
    await loadLists()
  } catch (e) {
    toast.error(refusal(e))
  } finally {
    Object.assign(deleting, { open: false, busy: false })
  }
}

// Rename and Delete are not in the prototype's header; they sit in its menu.
const listMenu = (): OverflowMenuItem[] => [
  { label: t('Rename'), value: 'rename' },
  { label: t('Delete'), value: 'delete', danger: true },
]

function onListMenu(list: List, item: OverflowMenuItem) {
  if (item.value === 'rename') askList(list)
  else if (item.value === 'delete') Object.assign(deleting, { open: true, list })
}

const importing = ref(false)

async function runExport() {
  try {
    const { name } = current.value!
    downloadBlob(await api.exportCSV(name), `${name}.csv`)
  } catch (e) {
    toast.error(refusal(e))
  }
}

// --- Its values ----------------------------------------------------------------

async function afterEntryChange() {
  await Promise.all([loadEntries(), loadLists()])
  current.value = lists.value.find((l) => l.id === current.value?.id) ?? current.value
}

/** The value a dialog is about, and who uses it. */
const about = reactive({ editing: false, deleting: false, entry: null as ListEntry | null, use: null as EntryUse | null })
const addValue = () => Object.assign(about, { editing: true, entry: null, use: null })
/** What can be done to a value depends on who uses it, so that is read first. */
async function ask(what: 'editing' | 'deleting', entry: ListEntry) {
  try {
    Object.assign(about, { entry, use: await api.entryUse(current.value!.name, entry.value), [what]: true })
  } catch (e) {
    toast.error(refusal(e))
  }
}

/** The place of the last value; the API counts from 0. */
const last = computed(() => (current.value?.entries ?? 0) - 1)

async function move(e: ListEntry, to: number) {
  try {
    await api.moveEntry(current.value!.name, e.value, to)
    await loadEntries()
  } catch (err) {
    toast.error(refusal(err))
  }
}

function entryMenu(e: ListEntry): OverflowMenuGroup[] {
  const first = e.position <= 0 && { disabled: true, hint: t('Already first') }
  const end = e.position >= last.value && { disabled: true, hint: t('Already last') }
  return [
    {
      items: [
        { label: t('Edit'), value: 'edit' },
        { label: t('Move to top'), value: 'top', ...first },
        { label: t('Move up'), value: 'up', ...first },
        { label: t('Move down'), value: 'down', ...end },
        { label: t('Move to end'), value: 'end', ...end },
      ],
    },
    { items: [{ label: t('Delete'), value: 'delete', danger: true }] },
  ]
}

function onEntryMenu(e: ListEntry, item: OverflowMenuItem) {
  const to: Record<string, number> = { top: 0, up: e.position - 1, down: e.position + 1, end: last.value }
  if (item.value === 'edit') void ask('editing', e)
  else if (item.value === 'delete') void ask('deleting', e)
  else if (item.value && item.value in to) void move(e, to[item.value]!)
}

const asEntry = (row: Record<string, unknown>) => row as unknown as ListEntry
/** What editors know a field by: "Release, Genre". */
const says = (f: FieldRef) => `${tabLabel(f.component)}, ${f.label || defaultLabel(f.field.split('.').at(-1)!)}`

onMounted(() => Promise.all([loadLists(), loadLanguages()]))
</script>

<template>
  <GTStack as="section" :aria-label="t('Lists')">
    <GTCluster as="header" align="start" justify="between">
      <div>
        <h2 v-if="props.heading" class="lo__title">{{ t('Lists') }}</h2>
        <p class="lo__lede">{{ t('Shared values, such as genres or venues, that option fields choose from.') }}</p>
      </div>
      <GTButton v-if="props.canEdit && lists.length" variant="primary" @click="askList(null)">{{ t('New list') }}</GTButton>
    </GTCluster>

    <GTAlert v-if="loadError" variant="error" role="alert">{{ loadError }}</GTAlert>
    <GTCluster v-else-if="loading" as="p" gap="sm" class="lo__wait"><GTSpinner size="sm" :aria-label="t('Loading…')" /> {{ t('One moment…') }}</GTCluster>
    <GTEmptyState
      v-else-if="!lists.length"
      :heading-level="3"
      :title="t('No lists yet')"
      :text="t('Create a list, then let an option field take its choices from it.')"
    >
      <GTButton v-if="props.canEdit" variant="primary" @click="askList(null)">{{ t('New list') }}</GTButton>
    </GTEmptyState>

    <div v-else class="lo__two">
      <nav class="lo__side" :aria-label="t('Lists')">
        <button
          v-for="l in lists"
          :key="l.id"
          type="button"
          class="lo__item"
          :class="{ 'lo__item--on': l.id === current?.id }"
          :aria-current="l.id === current?.id ? 'true' : undefined"
          @click="open(l)"
        >
          <GTIcon name="list" size="sm" aria-hidden="true" />
          <span class="lo__name">{{ l.label }}</span>{{ ' ' }}
          <span class="lo__count">{{ l.entries }}</span>
        </button>
      </nav>

      <GTStack v-if="current" as="article" class="lo__list" :aria-label="current.label">
        <GTCluster as="header" align="center" gap="sm">
          <h3 class="lo__title">{{ current.label }}</h3>
          <code class="lo__muted">{{ current.name }}</code>
          <span class="lo__sp" />
          <GTButton v-if="props.canEdit" variant="outlined" size="sm" @click="importing = true">{{ t('Import CSV') }}</GTButton>
          <GTButton variant="outlined" size="sm" @click="runExport">{{ t('Export CSV') }}</GTButton>
          <GTOverflowMenu v-if="props.canEdit" :items="listMenu()" align="right" :aria-label="t('Actions for {name}', { name: current.label })" @select="onListMenu(current, $event)" />
        </GTCluster>

        <GTSearchField
          :model-value="search"
          :label="t('Search values')"
          :placeholder="t('Search values')"
          :button-label="t('Search')"
          :debounce="250"
          @update:model-value="runSearch"
        />

        <GTCluster v-if="entriesLoading" as="p" gap="sm" class="lo__wait"><GTSpinner size="sm" :aria-label="t('Loading…')" /> {{ t('One moment…') }}</GTCluster>
        <GTEmptyState
          v-else-if="!entries.length"
          :heading-level="4"
          :live="!!search"
          :title="search ? t('No values match') : t('No values yet')"
          :text="search ? '' : t('Add values one by one or import a CSV file.')"
        />
        <GTTable v-else :columns="entryColumns" :rows="entryRows" :caption="current.label" density="compact">
          <template #cell-value="{ row }">
            <span :title="entryName(asEntry(row), props.locale, main)"><code>{{ row.value }}</code></span>
          </template>
          <template v-for="l in languages" :key="l" #[`cell-name_${l}`]="{ value }">
            <template v-if="value">{{ value }}</template><span v-else class="lo__muted">{{ t('No name') }}</span>
          </template>
          <template #cell-actions="{ row }">
            <GTOverflowMenu
              v-if="props.canEdit"
              :groups="entryMenu(asEntry(row))"
              align="right"
              :aria-label="t('Actions for {name}', { name: String(row.value) })"
              @select="onEntryMenu(asEntry(row), $event)"
            />
          </template>
        </GTTable>

        <GTPagination
          v-if="total > PAGE_SIZE"
          v-slot="range"
          v-model:page="page"
          :page-size="PAGE_SIZE"
          :total="total"
          :aria-label="t('Pages')"
          :previous-label="t('Previous')"
          :next-label="t('Next')"
        >
          {{ t('{from}–{to} of {total}', range) }}
        </GTPagination>
        <button v-if="props.canEdit" type="button" class="rz-addrow" @click="addValue"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('Add value') }}</button>
        <section class="lo__used" :aria-label="t('Used by')">
          <h4 v-if="usage.length" class="lo__by">{{ t('Used by') }}</h4>
          <ul v-if="usage.length">
            <li v-for="f in usage" :key="refName(f)"><FieldLink :field="f" /> <span class="lo__muted">{{ says(f) }}</span></li>
          </ul>
          <p v-else class="lo__muted">{{ t('No field uses this list yet.') }}</p>
        </section>
      </GTStack>
    </div>

    <ListDialog v-model:open="listDialog.open" :list="listDialog.list" :fields="listDialog.list ? usage : []" @saved="listSaved" />
    <template v-if="current">
      <ValueDialog v-model:open="about.editing" :list="current.name" :entry="about.entry" :use="about.use" :languages="languages" @saved="afterEntryChange" />
      <DeleteValueDialog v-if="about.entry && about.use" v-model:open="about.deleting" :list="current.name" :entry="about.entry" :use="about.use" :fields="usage" @deleted="afterEntryChange" />
      <ImportDialog v-model:open="importing" :list="current" @imported="afterEntryChange" />
    </template>
    <ConfirmDialog
      action="delete_list"
      v-model:open="deleting.open"
      :title="t('Delete the list {label}?', { label: deleting.list?.label ?? '' })"
      :message="t('Its {n} values go with it. A list that a field uses cannot be deleted.', { n: deleting.list?.entries ?? 0 })"
      :confirm-label="t('Delete')"
      :cancel-label="t('Cancel')"
      :loading="deleting.busy"
      destructive
      @confirm="deleteList"
    />
  </GTStack>
</template>

<style scoped>
.lo__title {
  margin: 0;
}
.lo__lede {
  margin: var(--space-xs) 0 0;
  color: var(--color-text-secondary);
}
.lo__two {
  display: flex;
  gap: var(--space-lg, 24px);
  align-items: flex-start;
}
.lo__side {
  width: 220px;
  flex: none;
  padding: 4px;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
  background: var(--rz-surface);
}
.lo__item {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 32px;
  padding: 0 8px;
  border: 0;
  border-radius: var(--rz-radius-sm);
  background: none;
  color: var(--rz-text);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.lo__item:hover {
  background: var(--rz-bg-subtle);
}
.lo__item--on,
.lo__item--on:hover {
  background: var(--rz-selection-soft);
  color: var(--rz-ink);
}
.lo__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lo__count {
  font-family: var(--rz-font-mono);
  font-size: 0.92em;
}
.lo__list {
  flex: 1;
  min-width: 0;
  padding: var(--space-md, 16px);
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
  background: var(--rz-surface);
}
.lo__muted {
  color: var(--rz-text-muted);
}
.lo__sp {
  flex: 1;
}
.lo__item:focus-visible {
  outline: 2px solid var(--rz-focus);
  outline-offset: 1px;
}
.lo__used ul,
.lo__used p {
  display: grid;
  gap: 4px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.lo__used li {
  overflow-wrap: anywhere;
}
.lo__by {
  margin: 0 0 4px;
  font-size: 13px;
}
@media (max-width: 720px) {
  .lo__two {
    flex-direction: column;
  }
  .lo__side,
  .lo__list {
    width: 100%;
  }
}
.lo__wait {
  margin: 0;
  color: var(--color-text-secondary);
}
</style>
