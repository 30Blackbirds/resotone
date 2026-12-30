<script setup lang="ts">
// Imports a file of values into a list (US-R256). The file is checked first,
// and what it does is shown row by row before anything is stored; the import
// then does exactly that. When the list changed in between, it shows what the
// file does now and asks again. One refused row stops the whole file.
import { GTAlert, GTBadge, GTButton, GTFileUpload, GTModal, GTSpinner, GTStack, GTTable, useToast } from '@grundtone/vue'
import CountList from '~/components/CountList.vue'
import { refusalData, taxonomyRefusal, useLists, type ImportCheck, type ImportRow, type List } from '~/composables/useLists'
import { uploadTexts } from '~/utils/grundtoneTexts'

/** How many rows are shown at first, and how many more at a time. */
const FIRST = 7
const MORE = 100

const open = defineModel<boolean>('open', { required: true })
const props = defineProps<{ list: List }>()
const emit = defineEmits<{ imported: [] }>()
const { t, locale } = useT()
const toast = useToast()
const api = useLists()

const file = shallowRef<File | null>(null)
const check = shallowRef<ImportCheck | null>(null)
const again = ref(false)
const error = ref('')
const busy = ref(false)
const most = ref(FIRST)
const unchangedToo = ref(false)

function show(c: ImportCheck) {
  check.value = c
  most.value = FIRST
  unchangedToo.value = false
}
/** Back to choosing a file. */
function reset() {
  file.value = check.value = null
  again.value = busy.value = false
  error.value = ''
}
watch(open, (now) => now && reset())

async function choose(chosen: File | undefined) {
  if (!chosen) return
  reset()
  file.value = chosen
  busy.value = true
  try {
    const c = await api.checkCSV(props.list.name, chosen)
    // Closed, or another file since.
    if (file.value === chosen) show(c)
  } catch (e) {
    if (file.value !== chosen) return
    reset()
    error.value = taxonomyRefusal(t, e)
  } finally {
    if (file.value === chosen) busy.value = false
  }
}

async function run() {
  if (!file.value || !check.value?.confirm) return
  busy.value = true
  error.value = ''
  try {
    const { added, updated } = await api.importCSV(props.list.name, file.value, check.value.confirm)
    toast.success(t('{added} added, {updated} updated', { added, updated }))
    open.value = false
    emit('imported')
  } catch (e) {
    const now = refusalData(e).check
    if (now) {
      show(now)
      again.value = true
    } else error.value = taxonomyRefusal(t, e)
  } finally {
    busy.value = false
  }
}

const refused = computed(() => check.value?.refused ?? 0)
const does = computed(() => (check.value ? check.value.added + check.value.updated : 0))
const counts = computed(() => {
  const c = check.value
  if (!c) return []
  const { added, updated, unchanged } = c
  if (!c.refused) {
    return [
      { key: 'new', n: added, says: added === 1 ? t('new value') : t('new values') },
      { key: 'changed', n: updated, says: updated === 1 ? t('value gets another name') : t('values get another name') },
      { key: 'unchanged', n: unchanged, says: unchanged === 1 ? t('is unchanged') : t('are unchanged') },
    ]
  }
  const fine = added + updated + unchanged
  const said = { added, updated, unchanged }
  return [
    { key: 'refused', n: c.refused, says: c.refused === 1 ? t('row is refused') : t('rows are refused') },
    { key: 'fine', n: fine, says: fine === 1 ? t('row is fine: {added} new, {updated} changed and {unchanged} unchanged', said) : t('rows are fine: {added} new, {updated} changed and {unchanged} unchanged', said) },
  ]
})

const of = (...status: ImportRow['status'][]) => (check.value?.rows ?? []).filter((r) => status.includes(r.status))
/** The refused rows, or else what changes, before what is new. */
const rows = computed(() => (refused.value ? of('refused') : [...of('changed'), ...of('new'), ...(unchangedToo.value ? of('unchanged') : [])]))
const shown = computed(() => rows.value.slice(0, most.value))
const left = computed(() => rows.value.length - shown.value.length)
const showing = computed(() => {
  const said = { n: shown.value.length, total: rows.value.length }
  if (refused.value) return t('Showing {n} of {total} rows that are refused', said)
  return unchangedToo.value ? t('Showing {n} of {total} rows', said) : t('Showing {n} of {total} rows that are new or changed', said)
})

const columns = computed(() => [
  { key: 'line', label: t('Line'), numeric: true },
  { key: 'status', label: t('What happens') },
  { key: 'value', label: t('Value') },
  ...(refused.value ? [{ key: 'problem', label: t('What is wrong') }] : (check.value?.languages ?? []).map((l) => ({ key: `name_${l}`, label: t('Name ({lang})', { lang: l }) }))),
])
/** A name after the import, and what there is to say about it. */
function nameIn(row: ImportRow, language: string) {
  const was = row.was?.[language]
  const said = row.names[language]
  if (row.status === 'changed' && said && said !== was) return { name: said, note: was ? t('was {name}', { name: was }) : t('had no name') }
  return { name: said ?? was ?? '', note: row.status === 'changed' && !said && was ? t('empty in the file, the name stays') : '' }
}
const asName = (cell: unknown) => cell as ReturnType<typeof nameIn>
const tableRows = computed(() =>
  shown.value.map((r) => ({ ...r, problem: wrong(r), ...Object.fromEntries((check.value?.languages ?? []).map((l) => [`name_${l}`, nameIn(r, l)])) })),
)
const badge = { new: { variant: 'neutral', says: () => t('New') }, changed: { variant: 'warning', says: () => t('Changed') }, unchanged: { variant: 'neutral', says: () => t('Unchanged') }, refused: { variant: 'error', says: () => t('Refused') } } as const
const badgeOf = (row: Record<string, unknown>) => badge[row.status as ImportRow['status']]

function wrong({ problem: p }: ImportRow): string {
  switch (p?.code) {
    case undefined:
      return ''
    case 'missing':
      return t('The value is missing')
    case 'dots':
      return t('A value cannot be . or ..')
    case 'duplicate':
      return t('The value is also on line {line}', { line: p?.line ?? 0 })
    case 'cells':
      return t('The row has more or fewer cells than the first line')
    case 'name':
      return t('The name in {lang} is too long or holds characters that cannot be shown', { lang: p?.language ?? '' })
    default:
      return t('The value is too long or holds characters that cannot be shown')
  }
}
</script>

<template>
  <GTModal v-model:open="open" :title="t('Import CSV into {list}', { list: list.label })" :size="check ? 'lg' : 'md'">
    <GTStack>
      <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
      <template v-if="check">
        <div class="im__file">
          <b class="im__name">{{ file?.name }}</b>
          <span class="im__muted">{{ check.rows.length === 1 ? t('1 row') : t('{n} rows', { n: check.rows.length }) }}</span>
          <GTButton variant="outlined" size="sm" class="im__other" :disabled="busy" @click="reset">{{ t('Choose another file') }}</GTButton>
        </div>
        <GTAlert v-if="again" variant="warning" role="alert">{{ t('The list was changed in the meantime. This is what the file does now. Nothing is saved yet.') }}</GTAlert>
        <div role="status"><CountList v-slot="{ line }" :lines="counts">{{ line.says }}</CountList></div>
        <template v-if="rows.length">
          <GTTable :columns="columns" :rows="tableRows" :caption="refused ? t('Rows that are refused') : t('What the file does')" density="compact" responsive>
            <template #cell-line="{ row }">{{ Number(row.line).toLocaleString(locale) }}</template>
            <template #cell-status="{ row }"><GTBadge size="sm" :variant="badgeOf(row).variant" :icon="row.status === 'refused' ? 'close' : undefined">{{ badgeOf(row).says() }}</GTBadge></template>
            <template #cell-value="{ row }"><code v-if="row.value" class="im__value">{{ row.value }}</code><span v-else class="im__muted">{{ t('Empty') }}</span></template>
            <template v-for="l in check.languages" :key="l" #[`cell-name_${l}`]="{ value }">
              <!-- One element, so that a card on a phone keeps the note under the name. -->
              <div>
                <span v-if="asName(value).name">{{ asName(value).name }}</span><span v-else class="im__muted">{{ t('No name') }}</span>{{ ' ' }}
                <small v-if="asName(value).note" class="im__note">{{ asName(value).note }}</small>
              </div>
            </template>
          </GTTable>
          <div v-if="left" class="im__more">
            <span class="im__muted">{{ showing }}</span>
            <GTButton variant="link" size="sm" @click="most += MORE">{{ t('Show {n} more', { n: Math.min(MORE, left) }) }}</GTButton>
          </div>
        </template>
        <div v-if="!refused && check.unchanged && !unchangedToo">
          <GTButton variant="link" size="sm" @click="unchangedToo = true">{{ check.unchanged === 1 ? t('Show the unchanged row') : t('Show the {n} unchanged rows', { n: check.unchanged }) }}</GTButton>
        </div>
        <GTAlert v-if="refused" variant="warning"><b>{{ t('Nothing can be imported while rows are refused.') }}</b> {{ t('Correct them in the file, and choose it again.') }}</GTAlert>
        <GTAlert v-else-if="!does" variant="info">{{ t('There is nothing to import: the list has every value and name in the file already.') }}</GTAlert>
        <GTAlert v-else variant="info"><b>{{ t('Nothing is saved yet.') }}</b> {{ t('Import adds values and changes names. It never deletes a value.') }}</GTAlert>
      </template>
      <p v-else-if="busy" class="im__wait" role="status"><GTSpinner size="sm" :aria-label="t('Loading…')" /> {{ t('Reading the file…') }}</p>
      <template v-else>
        <p class="im__lede">
          {{ t('The first column is the value; the others are names, one language per column (da, en …). New values are added, known values get the names from the file. You see what the file does before anything is saved.') }}
        </p>
        <GTFileUpload
          :label="t('CSV file')"
          :help-text="t('At most 5,000 rows and 1 MB. Comma or semicolon.')"
          v-bind="uploadTexts(t, locale)"
          accept=".csv,text/csv"
          :max-size="1048576"
          @change="choose($event[0])"
          @error="error = $event"
        />
      </template>
    </GTStack>
    <template #footer>
      <GTButton variant="outlined" @click="open = false">{{ t('Cancel') }}</GTButton>
      <GTButton v-if="check" variant="primary" :disabled="!!refused || !does" :loading="busy" @click="run">{{ refused || !does ? t('Import') : does === 1 ? t('Import 1 row') : t('Import {n} rows', { n: does }) }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.im__file {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 12px;
  align-items: center;
  padding: 8px 12px;
  border-radius: var(--rz-radius-sm);
  background: var(--rz-bg-subtle);
}
.im__name {
  overflow-wrap: anywhere;
}
.im__other {
  margin-inline-start: auto;
}
.im__muted,
.im__note {
  color: var(--rz-text-muted);
}
.im__note {
  display: block;
}
.im__value {
  overflow-wrap: anywhere;
}
.im__more {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  justify-content: space-between;
}
.im__lede,
.im__wait {
  margin: 0;
  color: var(--rz-text-muted);
}
.im__wait {
  display: flex;
  gap: 8px;
  align-items: center;
}
</style>
