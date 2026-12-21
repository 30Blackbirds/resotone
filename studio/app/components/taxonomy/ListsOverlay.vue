<script setup lang="ts">
// The Lists overlay (US-R250 to US-R258), self-contained so the shell can host
// it wherever it opens overlays. Every decision lives in useLists.ts, which is
// tested; this file only wires grundtone controls to it.
//
// The API refuses rather than loses data: a list used by a field, or a value
// held by documents, cannot be deleted or renamed, and the refusal is shown
// as it comes (taxonomyRefusal).
import {
  GTAlert,
  GTButton,
  GTConfirmDialog,
  GTFileUpload,
  GTInput,
  GTModal,
  GTOverflowMenu,
  GTSearchField,
  GTSpinner,
  GTTable,
  useToast,
} from '@grundtone/vue'
import type { OverflowMenuItem } from '@grundtone/vue'
import EmptyState from './EmptyState.vue'
import {
  entryLanguages,
  entryName,
  PAGE_SIZE,
  suggestName,
  taxonomyRefusal,
  useLists,
  validListName,
} from '~/composables/useLists'
import type { FieldRef, List, ListEntry } from '~/composables/useLists'

const props = withDefaults(
  // heading: false when the host's frame already titles it (the shell's overlay).
  defineProps<{ canEdit?: boolean; locale?: string; heading?: boolean }>(),
  { canEdit: true, locale: 'en', heading: true },
)

const { t } = useT()
const toast = useToast()
const api = useLists()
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

async function loadEntries() {
  if (!current.value) return
  entriesLoading.value = true
  try {
    const page = await api.entries(current.value.name, { search: search.value, offset: offset.value })
    entries.value = page.entries
    total.value = page.total
  } catch (e) {
    toast.error(refusal(e))
  } finally {
    entriesLoading.value = false
  }
}

function runSearch(q: string) {
  search.value = q
  offset.value = 0
  loadEntries()
}

function page(step: number) {
  offset.value = Math.max(0, offset.value + step * PAGE_SIZE)
  loadEntries()
}

const languages = computed(() => {
  const own = current.value?.languages?.length ? current.value.languages : entryLanguages(entries.value)
  return [...own].sort()
})

const listColumns = computed(() => [
  { key: 'label', label: t('List') },
  { key: 'name', label: t('Technical name') },
  { key: 'entries', label: t('Values'), numeric: true },
  { key: 'actions', label: t('Actions'), width: 'var(--space-2xl)' },
])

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

// --- New and renamed lists ---------------------------------------------------

const form = reactive({ open: false, editing: null as List | null, label: '', name: '', nameTouched: false, error: '', busy: false })

function startCreate() {
  Object.assign(form, { open: true, editing: null, label: '', name: '', nameTouched: false, error: '' })
}

function startRename(list: List) {
  Object.assign(form, { open: true, editing: list, label: list.label, name: list.name, nameTouched: true, error: '' })
}

watch(
  () => form.label,
  (label) => {
    if (!form.nameTouched) form.name = suggestName(label)
  },
)

const nameError = computed(() =>
  form.name && !validListName(form.name)
    ? t('Lower-case letters, digits and _; starts with a letter.')
    : '',
)

async function saveList() {
  if (!form.label.trim() || !validListName(form.name)) {
    form.error = t('Give the list a label and a technical name.')
    return
  }
  form.busy = true
  form.error = ''
  try {
    if (form.editing) {
      const change: { name?: string; label?: string } = { label: form.label }
      if (form.name !== form.editing.name) change.name = form.name
      const saved = await api.rename(form.editing.name, change)
      if (current.value?.id === saved.id) current.value = saved
      toast.success(t('List saved'))
    } else {
      const created = await api.create(form.name, form.label)
      toast.success(t('List created'))
      await loadLists()
      form.open = false
      return open(created)
    }
    form.open = false
    await loadLists()
  } catch (e) {
    form.error = refusal(e)
  } finally {
    form.busy = false
  }
}

// --- Deleting ----------------------------------------------------------------

const confirm = reactive({ open: false, title: '', message: '', busy: false, run: async () => {} })

function ask(title: string, message: string, run: () => Promise<void>) {
  Object.assign(confirm, { open: true, title, message, busy: false, run })
}

async function confirmed() {
  confirm.busy = true
  try {
    await confirm.run()
    confirm.open = false
  } catch (e) {
    confirm.open = false
    toast.error(refusal(e))
  } finally {
    confirm.busy = false
  }
}

function askDeleteList(list: List) {
  ask(
    t('Delete the list {label}?', { label: list.label }),
    t('Its {n} values go with it. A list that a field uses cannot be deleted.', { n: list.entries }),
    async () => {
      await api.remove(list.name)
      if (current.value?.id === list.id) current.value = null
      toast.success(t('List deleted'))
      await loadLists()
    },
  )
}

function askDeleteEntry(e: ListEntry) {
  ask(
    t('Delete the value {value}?', { value: e.value }),
    t('A value that documents use cannot be deleted.'),
    async () => {
      await api.removeEntry(current.value!.name, e.value)
      toast.success(t('Value deleted'))
      await afterEntryChange()
    },
  )
}

async function afterEntryChange() {
  await Promise.all([loadEntries(), loadLists()])
  current.value = lists.value.find((l) => l.id === current.value?.id) ?? current.value
}

// --- Entries -----------------------------------------------------------------

const entry = reactive({
  open: false,
  editing: null as ListEntry | null,
  value: '',
  names: {} as Record<string, string>,
  newLang: '',
  error: '',
  busy: false,
})

function startEntry(e?: ListEntry) {
  Object.assign(entry, {
    open: true,
    editing: e ?? null,
    value: e?.value ?? '',
    names: Object.fromEntries(languages.value.map((l) => [l, e?.names[l] ?? ''])),
    newLang: '',
    error: '',
  })
}

function addLanguage() {
  const l = entry.newLang.trim().toLowerCase()
  if (l && !(l in entry.names)) entry.names[l] = ''
  entry.newLang = ''
}

async function saveEntry() {
  const value = entry.value.trim()
  if (!value) {
    entry.error = t('A value is required.')
    return
  }
  const names = Object.fromEntries(Object.entries(entry.names).filter(([, v]) => v.trim()))
  entry.busy = true
  entry.error = ''
  try {
    const list = current.value!.name
    if (entry.editing) {
      const change: { value?: string; names?: Record<string, string> } = { names }
      if (value !== entry.editing.value) change.value = value
      await api.updateEntry(list, entry.editing.value, change)
    } else {
      await api.addEntries(list, [{ value, names }])
    }
    entry.open = false
    toast.success(t('Value saved'))
    await afterEntryChange()
  } catch (e) {
    entry.error = refusal(e)
  } finally {
    entry.busy = false
  }
}

async function move(e: ListEntry, by: number) {
  try {
    await api.moveEntry(current.value!.name, e.value, Math.max(1, e.position + by))
    await loadEntries()
  } catch (err) {
    toast.error(refusal(err))
  }
}

function entryMenu(e: ListEntry): OverflowMenuItem[] {
  return [
    { label: t('Edit'), value: 'edit' },
    { label: t('Move up'), value: 'up', disabled: e.position <= 1 },
    { label: t('Move down'), value: 'down', disabled: e.position >= (current.value?.entries ?? 0) },
    { label: t('Delete'), value: 'delete', danger: true },
  ]
}

function onEntryMenu(e: ListEntry, item: OverflowMenuItem) {
  if (item.value === 'edit') startEntry(e)
  else if (item.value === 'up') move(e, -1)
  else if (item.value === 'down') move(e, 1)
  else if (item.value === 'delete') askDeleteEntry(e)
}

function listMenu(): OverflowMenuItem[] {
  return [
    { label: t('Rename'), value: 'rename' },
    { label: t('Delete'), value: 'delete', danger: true },
  ]
}

function onListMenu(list: List, item: OverflowMenuItem) {
  if (item.value === 'rename') startRename(list)
  else if (item.value === 'delete') askDeleteList(list)
}

// --- CSV ---------------------------------------------------------------------

const csv = reactive({ open: false, file: null as File | null, error: '', busy: false })

function startImport() {
  Object.assign(csv, { open: true, file: null, error: '' })
}

async function runImport() {
  if (!csv.file) {
    csv.error = t('Choose a CSV file.')
    return
  }
  csv.busy = true
  csv.error = ''
  try {
    const res = await api.importCSV(current.value!.name, csv.file)
    csv.open = false
    toast.success(t('{added} added, {updated} updated', { added: res.added, updated: res.updated }))
    await afterEntryChange()
  } catch (e) {
    csv.error = refusal(e)
  } finally {
    csv.busy = false
  }
}

// TODO(grundtone): no helper to save a Blob as a file; this stands in until it ships.
async function runExport() {
  try {
    const blob = await api.exportCSV(current.value!.name)
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = `${current.value!.name}.csv`
    a.click()
    URL.revokeObjectURL(url)
  } catch (e) {
    toast.error(refusal(e))
  }
}

const asEntry = (row: Record<string, unknown>) => row as unknown as ListEntry
const asList = (row: Record<string, unknown>) => row as unknown as List
const fieldRefs = computed(() => usage.value.map((f) => `${f.component}.${f.field}`).join(', '))

onMounted(loadLists)
</script>

<template>
  <section class="lo" :aria-label="t('Lists')">
    <header class="lo__head">
      <div>
        <h2 v-if="props.heading" class="lo__title">{{ t('Lists') }}</h2>
        <p class="lo__lede">{{ t('Shared values, such as genres or venues, that option fields choose from.') }}</p>
      </div>
      <GTButton v-if="props.canEdit" variant="primary" @click="startCreate">{{ t('New list') }}</GTButton>
    </header>

    <GTAlert v-if="loadError" variant="error" role="alert">{{ loadError }}</GTAlert>
    <p v-else-if="loading" class="lo__wait"><GTSpinner size="sm" /> {{ t('One moment…') }}</p>
    <EmptyState
      v-else-if="!lists.length"
      :title="t('No lists yet')"
      :text="t('Create a list, then let an option field take its choices from it.')"
    />

    <div v-else class="lo__body">
      <GTTable :columns="listColumns" :rows="lists as unknown as Record<string, unknown>[]" :caption="t('Lists')" density="compact">
        <template #cell-label="{ row }">
          <GTButton variant="link" @click="open(asList(row))">{{ row.label }}</GTButton>
        </template>
        <template #cell-name="{ value }"><code>{{ value }}</code></template>
        <template #cell-actions="{ row }">
          <GTOverflowMenu
            v-if="props.canEdit"
            :items="listMenu()"
            align="right"
            :aria-label="t('Actions for {name}', { name: String(row.label) })"
            @select="onListMenu(asList(row), $event)"
          />
        </template>
      </GTTable>

      <article v-if="current" class="lo__list" :aria-label="current.label">
        <header class="lo__head">
          <div>
            <h3 class="lo__title">{{ current.label }} <code>{{ current.name }}</code></h3>
            <p class="lo__lede">
              <template v-if="usage.length">{{ t('Used by {fields}', { fields: fieldRefs }) }}</template>
              <template v-else>{{ t('No field uses this list yet.') }}</template>
            </p>
          </div>
          <div class="lo__actions">
            <GTButton variant="outlined" @click="runExport">{{ t('Export CSV') }}</GTButton>
            <GTButton v-if="props.canEdit" variant="outlined" @click="startImport">{{ t('Import CSV') }}</GTButton>
            <GTButton v-if="props.canEdit" variant="primary" @click="startEntry()">{{ t('Add value') }}</GTButton>
          </div>
        </header>

        <GTSearchField
          :model-value="search"
          :label="t('Search values')"
          :button-label="t('Search')"
          @submit="runSearch"
        />

        <p v-if="entriesLoading" class="lo__wait"><GTSpinner size="sm" /> {{ t('One moment…') }}</p>
        <EmptyState
          v-else-if="!entries.length"
          :title="search ? t('No values match') : t('No values yet')"
          :text="search ? '' : t('Add values one by one or import a CSV file.')"
        />
        <GTTable v-else :columns="entryColumns" :rows="entryRows" :caption="current.label" density="compact">
          <template #cell-value="{ row }">
            <span :title="entryName(asEntry(row), props.locale)"><code>{{ row.value }}</code></span>
          </template>
          <template #cell-actions="{ row }">
            <GTOverflowMenu
              v-if="props.canEdit"
              :items="entryMenu(asEntry(row))"
              align="right"
              :aria-label="t('Actions for {name}', { name: String(row.value) })"
              @select="onEntryMenu(asEntry(row), $event)"
            />
          </template>
        </GTTable>

        <!-- TODO(grundtone): no pagination component; buttons stand in. -->
        <nav v-if="total > PAGE_SIZE" class="lo__pager" :aria-label="t('Pages')">
          <GTButton variant="outlined" size="sm" :disabled="offset === 0" @click="page(-1)">{{ t('Previous') }}</GTButton>
          <span>{{ t('{from}–{to} of {total}', { from: offset + 1, to: Math.min(offset + PAGE_SIZE, total), total }) }}</span>
          <GTButton variant="outlined" size="sm" :disabled="offset + PAGE_SIZE >= total" @click="page(1)">{{ t('Next') }}</GTButton>
        </nav>
      </article>
    </div>

    <GTModal v-model:open="form.open" :title="form.editing ? t('Rename list') : t('New list')" :close-label="t('Close')">
      <form class="lo__form" @submit.prevent="saveList">
        <GTAlert v-if="form.error" variant="error" role="alert">{{ form.error }}</GTAlert>
        <GTInput v-model="form.label" :label="t('Label')" name="label" block required />
        <GTInput
          v-model="form.name"
          :label="t('Technical name')"
          name="name"
          block
          required
          :help-text="t('Fields refer to the list by this name.')"
          :error-text="nameError"
          @input="form.nameTouched = true"
        />
      </form>
      <template #footer>
        <GTButton variant="outlined" @click="form.open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" :loading="form.busy" @click="saveList">{{ t('Save') }}</GTButton>
      </template>
    </GTModal>

    <GTModal v-model:open="entry.open" :title="entry.editing ? t('Edit value') : t('Add value')" :close-label="t('Close')">
      <form class="lo__form" @submit.prevent="saveEntry">
        <GTAlert v-if="entry.error" variant="error" role="alert">{{ entry.error }}</GTAlert>
        <GTInput
          v-model="entry.value"
          :label="t('Value')"
          name="value"
          block
          required
          :help-text="t('What documents store. Changing it is refused while documents use it.')"
        />
        <GTInput
          v-for="(_, lang) in entry.names"
          :key="lang"
          v-model="entry.names[lang]"
          :label="t('Name ({lang})', { lang })"
          :name="`name-${lang}`"
          block
        />
        <div class="lo__lang">
          <GTInput v-model="entry.newLang" :label="t('Add a language')" name="new-lang" placeholder="da" />
          <GTButton variant="outlined" size="sm" @click="addLanguage">{{ t('Add') }}</GTButton>
        </div>
      </form>
      <template #footer>
        <GTButton variant="outlined" @click="entry.open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" :loading="entry.busy" @click="saveEntry">{{ t('Save') }}</GTButton>
      </template>
    </GTModal>

    <GTModal v-model:open="csv.open" :title="t('Import CSV')" :close-label="t('Close')">
      <div class="lo__form">
        <GTAlert v-if="csv.error" variant="error" role="alert">{{ csv.error }}</GTAlert>
        <p class="lo__lede">
          {{ t('The first column is the value; the others are names, one language per column (da, en …). New values are added, known values get the names from the file. Nothing is deleted.') }}
        </p>
        <GTFileUpload
          :label="t('CSV file')"
          :help-text="t('At most 5,000 rows and 1 MB. Comma or semicolon.')"
          accept=".csv,text/csv"
          :max-size="1048576"
          @change="csv.file = $event[0] ?? null"
          @error="csv.error = $event"
        />
      </div>
      <template #footer>
        <GTButton variant="outlined" @click="csv.open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" :loading="csv.busy" @click="runImport">{{ t('Import') }}</GTButton>
      </template>
    </GTModal>

    <GTConfirmDialog
      v-model:open="confirm.open"
      :title="confirm.title"
      :message="confirm.message"
      :confirm-label="t('Delete')"
      :cancel-label="t('Cancel')"
      :loading="confirm.busy"
      destructive
      @confirm="confirmed"
    />
  </section>
</template>

<style scoped>
/* TODO(grundtone): no layout primitives (stack, cluster, header row with actions);
   these few rules stand in until grundtone ships them. */
.lo {
  display: grid;
  gap: var(--space-md);
}
.lo__head {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-md);
  align-items: flex-start;
  justify-content: space-between;
}
.lo__title {
  margin: 0;
}
.lo__lede {
  margin: var(--space-xs) 0 0;
  color: var(--color-text-secondary);
}
.lo__body,
.lo__list,
.lo__form {
  display: grid;
  gap: var(--space-md);
}
.lo__list {
  padding-top: var(--space-md);
  border-top: 1px solid var(--color-border-light);
}
.lo__actions,
.lo__pager,
.lo__lang {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-sm);
  align-items: flex-end;
}
.lo__pager {
  align-items: center;
  justify-content: flex-end;
}
.lo__wait {
  display: flex;
  gap: var(--space-sm);
  align-items: center;
  color: var(--color-text-secondary);
}
</style>
