<script setup lang="ts">
// Components (US-R200 to US-R243): the project's content types and the
// components that go inside them, grouped by kind, with the fields of the
// chosen one and the settings of the chosen field. Everything done to the
// fields is a draft until Save, which sends it in one step; only deleting or
// restoring a field acts at once, after asking. Below Admin it can be read.
//
// The component is in the address (?tab=), so it survives a reload; a link to
// one of its fields has that too (?field=).
import {
  GTAlert,
  GTBadge,
  GTButton,
  GTCheckbox,
  GTCluster,
  GTEmptyState,
  GTIcon,
  GTInput,
  GTModal,
  GTRadioGroup,
  GTSelect,
  GTSpinner,
  GTStack,
  useToast,
} from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import FieldChangeDialog, { type FieldChange } from '~/components/model/FieldChangeDialog.vue'
import FieldList from '~/components/model/FieldList.vue'
import FieldSettings from '~/components/model/FieldSettings.vue'
import RemoveChoicesDialog from '~/components/model/RemoveChoicesDialog.vue'
import { useComponents, type Confirmed, type Filled, type RemovedChoices, type TypePreview } from '~/composables/useComponents'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { useLists, type List } from '~/composables/useLists'
import type { Field, FieldType } from '~/composables/useResonans'
import {
  addField, changeField, changedSettings, dependsOn, dropField, droppedSettings, duplicateField, fieldNameProblem, isChanged, isReordered,
  namedComponents, onlyTranslates, rebase, reshapedFields, savedNames, sharedNames, toDraft, toFields, typeDefaults, withSavedType, withType,
  type DraftField, type Reshaped,
} from '~/utils/componentDraft'
import { optionName } from '~/utils/choices'
import type { ComponentKind, FieldTypeInfo, ModelComponent } from '~/utils/components'
import { apiError } from '~/utils/editor/errors'
import { apiText, errorText } from '~/utils/errorText'
import { componentKinds, settingLabels, typeLabels } from '~/utils/fieldOptions'
import { componentNameProblem, moveItem } from '~/utils/globals'
import { GLOBAL_NAME } from '~/utils/names'
import { track } from '~/utils/telemetry'
import { atLeast } from '~/utils/workspace'

const { t, locale } = useT()
const { main } = useContentLanguages()
const toast = useToast()
const route = useRoute()
const router = useRouter()
const shell = useShell()
const ws = useWorkspace()
const api = useComponents()
const { listAssets } = useResonans()

// In development mode there is no role, so everything is offered; the server
// still decides.
const canEdit = computed(() => !ws.role.value || atLeast(ws.role.value, 'admin'))

const kinds = computed(() => componentKinds(t))
const kindOf = (k: ComponentKind) => kinds.value.find((x) => x.value === k)!
const typeName = computed(() => typeLabels(t))
const settingName = computed(() => settingLabels(t))

const components = ref<ModelComponent[]>([])
const types = ref<FieldTypeInfo[]>([])
const lists = ref<List[]>([])
const projectAlt = ref(false)
const loading = ref(true)
const loadError = ref('')

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    ;[components.value, types.value] = await Promise.all([api.list(), api.fieldTypes()])
    track('components.viewed', { components: components.value.length })
    show(wanted.value, String(route.query.field ?? ''))
  } catch (e) {
    loadError.value = errorText(t, e)
  } finally {
    loading.value = false
  }
}
onMounted(() => {
  void load()
  // Both only fill in choices; the screen works without them.
  useLists().lists().then((l) => (lists.value = l)).catch(() => {})
  listAssets({ limit: 1 }).then((p) => (projectAlt.value = p.rules.requireAlt)).catch(() => {})
})

// --- the list -------------------------------------------------------------------
const onlyUnused = ref(false)
const unused = computed(() => components.value.filter((c) => c.usage?.unused).length)
const groups = computed(() =>
  kinds.value.map((k) => ({ ...k, items: components.value.filter((c) => c.kind === k.value && (!onlyUnused.value || c.usage?.unused)) })).filter((g) => g.items.length),
)
function filterUnused(on: boolean) {
  onlyUnused.value = on
  if (on) track('components.unused_listed', { components: unused.value })
}

// --- the component ----------------------------------------------------------------
// What is open: a component as it was read, with the version it had then, and
// the draft made from it. They change together or not at all, so a save always
// says which version its draft came from. The list may be newer.
interface Opened {
  component: ModelComponent
  draft: DraftField[]
}
const opened = shallowRef<Opened | null>(null)
const current = computed(() => {
  const c = opened.value?.component
  return c ? { ...c, usage: components.value.find((x) => x.id === c.id)?.usage } : null
})
const draft = computed({
  get: () => opened.value?.draft ?? [],
  set: (d) => {
    if (opened.value) opened.value = { ...opened.value, draft: d }
  },
})
const fieldKey = ref('')
const field = computed(() => draft.value.find((f) => f.key === fieldKey.value) ?? draft.value[0])
const dirty = computed(() => !!current.value && isChanged(current.value, draft.value))
const removed = computed(() => current.value?.fields.filter((f) => f.removed) ?? [])

const wanted = computed(() => components.value.find((c) => c.name === route.query.tab) ?? groups.value[0]?.items[0])

function show(c: ModelComponent | undefined, fieldName = '') {
  opened.value = c ? { component: { ...c }, draft: toDraft(c) } : null
  fieldKey.value = draft.value.find((f) => f.name === fieldName)?.key ?? draft.value[0]?.key ?? ''
  clearErrors()
}

// The window asks before closing with unsaved changes; so does another component.
watch(dirty, (d) => (shell.overlayDirty.value = d), { immediate: true })
onBeforeUnmount(() => (shell.overlayDirty.value = false))
const next = ref<{ name: string; field: string } | null>(null)
function choose(name: string, fieldName = '') {
  if (name === current.value?.name) {
    fieldKey.value = draft.value.find((f) => f.name === fieldName)?.key ?? fieldKey.value
    return
  }
  if (dirty.value) next.value = { name, field: fieldName }
  else void openComponent(name, fieldName)
}
async function openComponent(name: string, fieldName = '') {
  next.value = null
  show(components.value.find((c) => c.name === name), fieldName)
  await router.replace({ query: { ...route.query, tab: name, field: undefined } })
}

/** Whether `c` is still what is open, and not opened anew since: every opening
 *  has an object of its own. */
const isOpen = (c: ModelComponent) => opened.value?.component === c

/** Takes the API's answer to a change of `from`. The open draft goes on from
 *  it, unless another component was opened while the answer was on its way. */
function take(from: ModelComponent, answer: ModelComponent, next: (now: DraftField[]) => DraftField[]) {
  components.value = components.value.map((x) => (x.id === answer.id ? { ...answer, usage: x.usage } : x))
  if (isOpen(from)) opened.value = { component: answer, draft: next(draft.value) }
  else if (current.value?.id === answer.id && !dirty.value) show(answer, field.value?.name)
  if (namedComponents(from) !== namedComponents(answer)) void readUsage()
}

/** Reads again where every component is used. It costs a look through all
 *  documents, so only a change that can move it asks. */
async function readUsage() {
  const list = await api.list().catch(() => null)
  if (!list) return
  const have = new Map(components.value.map((c) => [c.id, c]))
  // An answer to a later change may have overtaken this one.
  components.value = list.map((c) => {
    const mine = have.get(c.id)
    return mine && mine.version > c.version ? { ...mine, usage: c.usage } : c
  })
}

const usedBy = computed(() => (current.value?.usage?.fields ?? []).map((ref) => ({ ref, component: ref.split('.')[0]!, field: ref.split('.').slice(1).join('.') })))

// --- what went wrong ----------------------------------------------------------------
const error = ref('')
const stale = ref(false)
const problems = ref<{ field?: string; setting: string; message: string }[]>([])
const problemSays = (p: { message: string }) => apiText(t, p.message) ?? t('Something in the form is not right. Check it and try again.')
const errors = computed(() =>
  Object.fromEntries(problems.value.filter((p) => p.field === field.value?.name).map((p) => [p.setting, p.message])),
)
function clearErrors() {
  error.value = ''
  stale.value = false
  problems.value = []
}
/** What a refused change of a component says. What was typed stays on screen. */
function refuse(e: unknown, c: ModelComponent) {
  const err = apiError(e)
  if (!isOpen(c)) {
    toast.error(`${c.name}: ${errorText(t, err)}`)
    return
  }
  const { data } = err
  if (Array.isArray(data.problems)) {
    problems.value = (data.problems as typeof problems.value).map((p) => ({ ...p, message: problemSays(p) }))
    error.value = t('Fix this before saving')
    return
  }
  if (err.code === 'field_is_condition') {
    error.value = t('Other fields are shown only when this one is filled in: {fields}. Change them and save first.', { fields: (data.fields as string[]).join(', ') })
  } else if (err.code === 'field_taken') {
    error.value = t('The component already has a field with this name. A deleted field keeps its name.')
  } else if (err.status === 409) {
    stale.value = true
    error.value = t('Someone else changed this component. Load it again and make your change once more.')
  } else if (err.status === 0) {
    error.value = t('Could not save, your changes are kept')
  } else {
    error.value = errorText(t, err)
  }
}

// --- save -----------------------------------------------------------------------------
const busy = ref('')
const askRename = ref(false)
const renames = computed(() => draft.value.filter((f) => f.was && f.was !== f.name))
const renamesSay = computed(() =>
  t('Stored values follow the new names: {names}. A site that reads the old names stops finding them.', { names: renames.value.map((f) => t('{from} to {to}', { from: f.was, to: f.name })).join(', ') }),
)

// Fields that keep their values in another way from now on, and Component fields
// that documents get a component in: what that does is said before the save.
const changing = reactive({ open: false, changes: [] as FieldChange[], fills: [] as Filled[], again: false, reading: false })

// Choices that documents use and that are gone from the draft. Only the server
// knows which, so it is asked by saving: it saves nothing before that is
// confirmed.
const removing = reactive({ open: false, fields: [] as RemovedChoices[], again: false })
/** What has been confirmed for the save that is under way. */
let confirmed: Confirmed = {}
const choiceName = (name: string, value: string) => {
  const f = opened.value?.component.fields.find((x) => x.name === name)
  return f ? optionName(f, value, locale.value, main.value) : value
}

/** What `to` does to the values stored in the saved field `was`. */
const previewOf = (c: ModelComponent, was: string, to: DraftField, offset = 0) =>
  api.previewType(c.id, was, toFields([{ ...to, was: '', showWhen: undefined }])[0]!, offset)

const called = (settings: string[]) => settings.map((s) => settingName.value[s] ?? s)
const changeOf = ({ from, to }: Reshaped, preview: TypePreview): FieldChange => ({
  from, to, preview, dropped: from.type === to.type ? [] : called(droppedSettings(from, to)),
})

async function save() {
  clearErrors()
  const shared = sharedNames(draft.value)
  problems.value = draft.value.flatMap((f) => {
    const why = fieldNameProblem(f.name, shared)
    return why ? [{ field: f.name, setting: 'name', message: nameMessage(why) }] : []
  })
  if (problems.value.length) {
    error.value = t('Fix this before saving')
    return
  }
  if (!opened.value || busy.value) return
  const c = opened.value.component
  confirmed = {}
  const reshaped = reshapedFields(c, draft.value).filter((r) => !onlyTranslates(r))
  if (reshaped.length) {
    busy.value = 'save'
    try {
      const previews = await Promise.all(reshaped.map((r) => previewOf(c, r.from.name, r.to)))
      if (!isOpen(c)) return
      const changes = reshaped.map((r, i) => changeOf(r, previews[i]!)).filter((x) => x.preview.values || x.dropped.length)
      Object.assign(changing, { changes, fills: [], again: false, open: changes.length > 0 })
      if (changing.open) return
    } catch (e) {
      refuse(e, c)
      return
    } finally {
      busy.value = ''
    }
  }
  // A site that reads the old name stops finding the value: that is said first.
  if (renames.value.length) askRename.value = true
  else void send()
}

/** The report on the screen is what is confirmed. */
function confirmChange() {
  if (changing.fills.length) void send({ filled: Object.fromEntries(changing.fills.map((f) => [f.field, f.confirm])) })
  else void send({ dropped: Object.fromEntries(changing.changes.flatMap(({ from, preview: { dropped } }) => (dropped ? [[from.name, dropped.confirm]] : []))) })
}

/** The next values that lose something. When they are others by now, the list
 *  starts again with them. */
async function showMore(name: string) {
  const c = opened.value!.component
  const { from, to, preview: { dropped: shown } } = changing.changes.find((x) => x.from.name === name)!
  changing.reading = true
  try {
    let preview = await previewOf(c, name, to, shown!.first.length)
    if (preview.dropped?.confirm === shown!.confirm) preview.dropped.first = [...shown!.first, ...preview.dropped.first]
    else {
      preview = await previewOf(c, name, to)
      changing.again = true
    }
    changing.changes = changing.changes.map((x) => (x.from.name === name ? changeOf({ from, to }, preview) : x))
  } catch (e) {
    changing.open = false
    refuse(e, c)
  } finally {
    changing.reading = false
  }
}

async function send(also: Confirmed = {}) {
  askRename.value = false
  confirmed = { ...confirmed, ...also }
  if (!opened.value || busy.value) return
  const { component: c, draft: sent } = opened.value
  busy.value = 'save'
  try {
    const saved = await api.save(c, toFields(sent, confirmed))
    report(c, sent)
    if (isOpen(c)) fieldKey.value = savedNames(sent).get(fieldKey.value) ?? fieldKey.value
    take(c, saved, (now) => rebase(now, sent, saved))
    changing.open = removing.open = false
    toast.success(t('Saved'))
  } catch (e) {
    if (!askAgain(e, c, sent)) {
      changing.open = removing.open = false
      refuse(e, c)
    }
  } finally {
    busy.value = ''
  }
}

/** Shows what the save would do to documents when that is not what was
 *  confirmed: used choices, values that are lost, or components they get. */
function askAgain(e: unknown, c: ModelComponent, sent: DraftField[]): boolean {
  const { code, data } = apiError(e)
  if (!isOpen(c)) return false
  if (code === 'confirm_removed') {
    Object.assign(removing, { fields: data.removed as RemovedChoices[], again: !!confirmed.removed, open: true })
    changing.open = false
    return true
  }
  if (code === 'confirm_filled') {
    Object.assign(changing, { changes: [], fills: data.filled as Filled[], again: !!confirmed.filled, open: true })
    removing.open = false
    return true
  }
  const now = code === 'confirm_dropped' && reshapedFields(c, sent).find((r) => r.from.name === data.field)
  if (!now) return false
  removing.open = false
  const next = changeOf(now, data.preview as TypePreview)
  const known = changing.changes.some((x) => x.from.name === data.field)
  const changes = known ? changing.changes.map((x) => (x.from.name === data.field ? next : x)) : [...changing.changes, next]
  Object.assign(changing, { changes, fills: [], again: true, open: true })
  return true
}

/** One event for each kind of change in a save: names of settings and types,
 *  never what was typed. */
function report(c: ModelComponent, was: DraftField[]) {
  track('component.saved', { fields: was.length })
  for (const f of was.filter((x) => !x.was)) track('field.added', { type: f.type })
  if (isReordered(c, was)) track('field.reordered', { fields: was.length })
  const renamed = was.filter((f) => f.was && f.was !== f.name).length
  if (renamed) track('field.renamed', { fields: renamed })
  for (const f of was) {
    const from = c.fields.find((x) => x.name === f.was)?.type
    if (from && from !== f.type) track('field.type_changed', { from, to: f.type })
  }
  const changed = changedSettings(c, was).filter((x) => x !== 'name' && x !== 'type')
  if (changed.length) track('field.updated', { settings: changed.join(',') })
}

async function reload() {
  const { id } = opened.value!.component
  await load()
  if (!loadError.value) show(components.value.find((c) => c.id === id) ?? components.value[0])
}

// --- fields -----------------------------------------------------------------------------
const change = (c: Partial<Field>) => (draft.value = changeField(draft.value, field.value!.key, c))
const move = (from: number, to: number) => (draft.value = moveItem(draft.value, from, to))
const takenNames = computed(() => [...draft.value.map((f) => f.name), ...removed.value.map((f) => f.name)])

const nestable = computed(() => components.value.filter((c) => c.kind === 'nestable' || c.kind === 'universal').map((c) => c.name))
const contentTypes = computed(() => components.value.filter((c) => c.kind === 'content_type').map((c) => c.name))
const defaultsFor = (type: FieldType) => typeDefaults(type, nestable.value, contentTypes.value)

const nameMessage = (why: 'empty' | 'shape' | 'taken') =>
  why === 'empty' ? t('Enter a name.') : why === 'shape' ? t('Start with a letter; then letters, digits and _ only.') : t('The component already has a field with this name.')

// Add field, and the name of a copy: one dialog.
const adding = reactive({ open: false, copyOf: '', name: '', type: 'string' as FieldType, component: '', required: false, i18n: true, tried: false })
const addingInfo = computed(() => types.value.find((x) => x.type === adding.type))
const addingError = computed(() => {
  const why = adding.tried ? fieldNameProblem(adding.name, takenNames.value) : ''
  return why ? nameMessage(why) : ''
})
/** A Component field takes one component, and which one is never guessed. */
const asksComponent = computed(() => !adding.copyOf && adding.type === 'component')
const componentError = computed(() => (adding.tried && asksComponent.value && !adding.component ? t('Choose a component.') : ''))
const offered = computed(() => types.value.filter((x) => x.offered).map((x) => ({ value: x.type, label: typeName.value[x.type] ?? x.label })))
function startAdd() {
  Object.assign(adding, { open: true, copyOf: '', name: '', type: 'string', component: '', required: false, i18n: true, tried: false })
}
function startCopy() {
  Object.assign(adding, { open: true, copyOf: field.value!.key, name: '', tried: false })
}
watch(() => adding.type, () => (adding.i18n = !!addingInfo.value?.translatedByDefault))
function add() {
  adding.tried = true
  if (addingError.value || componentError.value) return
  const name = adding.name.trim()
  if (adding.copyOf) {
    draft.value = duplicateField(draft.value, adding.copyOf, name)
  } else {
    draft.value = addField(draft.value, {
      name,
      type: adding.type,
      ...(adding.required && { required: true }),
      ...(addingInfo.value?.translatable && adding.i18n && { i18n: true }),
      ...defaultsFor(adding.type),
      ...(asksComponent.value && { component: adding.component }),
    })
  }
  fieldKey.value = draft.value.find((f) => f.name === name)!.key
  adding.open = false
}

// Another type only changes the draft. What it does to stored values and which
// rules go is said at Save; the saved type again brings its rules back.
function changeType(type: FieldType) {
  const f = field.value!
  const to = types.value.find((x) => x.type === type)
  if (!to || type === f.type) return
  clearErrors()
  const saved = toDraft(opened.value!.component).find((x) => x.name === f.was)
  const next = saved?.type === type ? withSavedType(f, saved) : withType(f, to, defaultsFor(type))
  // Another field may have become the title in the meantime.
  if (draft.value.some((x) => x.key !== f.key && x.useAsTitle)) next.useAsTitle = undefined
  draft.value = draft.value.map((x) => (x.key === f.key ? next : x))
}

// How many values the open field has, for what the type menu and Translated say
// about them. A component that is in no document has none.
const stored = reactive({ key: '', values: 0 })
watch(
  () => (canEdit.value && field.value?.was ? `${current.value!.id} ${current.value!.version} ${field.value.was}` : ''),
  async (key) => {
    Object.assign(stored, { key, values: 0 })
    if (!key || !current.value!.usage?.documents) return
    const values = await countValues(opened.value!.component, field.value!.was)
    if (stored.key === key) stored.values = values ?? 0
  },
  { immediate: true },
)

// Deleting a field acts at once, so it asks and says how many values are in it.
const dropping = reactive({ open: false, key: '', name: '', message: '', busy: false })
async function askDrop() {
  const c = opened.value!.component
  const f = field.value!
  clearErrors()
  const waiting = dependsOn(draft.value, f.key)
  if (waiting.length) {
    error.value = t('Other fields are shown only when this one is filled in: {fields}. Change them and save first.', { fields: waiting.join(', ') })
    return
  }
  const values = f.was ? await countValues(c, f.was) : 0
  if (!isOpen(c)) return
  Object.assign(dropping, { open: true, busy: false, key: f.key, name: f.name, message: dropMessage(values) })
}
/** How many values a saved field has, or null when they cannot be counted. */
const countValues = (c: ModelComponent, name: string) =>
  api.previewType(c.id, name, c.fields.find((x) => x.name === name)!).then((p) => p.values).catch(() => null)
function dropMessage(values: number | null) {
  if (values === null) {
    return t('How many documents have a value in it could not be counted. Values are no longer shown to editors or delivered, but they are kept, and you can restore the field.')
  }
  return values
    ? t('Stored values: {n}. They are no longer shown to editors or delivered, but they are kept, and you can restore the field.', { n: values })
    : t('No document has a value in it.')
}
async function drop() {
  const c = opened.value!.component
  const { key } = dropping
  const at = draft.value.findIndex((f) => f.key === key)
  const f = draft.value[at]!
  dropping.busy = true
  try {
    if (f.was) {
      const { component } = await api.removeField(c, f.was)
      take(c, component, (now) => dropField(now, key))
      track('field.deleted', { type: f.type })
      toast.success(t('Field deleted'))
    } else {
      draft.value = dropField(draft.value, key)
    }
    fieldKey.value = draft.value[Math.min(at, draft.value.length - 1)]?.key ?? ''
  } catch (e) {
    refuse(e, c)
  } finally {
    dropping.open = false
    dropping.busy = false
  }
}
async function restore(name: string) {
  if (busy.value) return
  const c = opened.value!.component
  clearErrors()
  const first = removed.value.find((f) => f.name === name)?.showWhen
  if (first && removed.value.some((f) => f.name === first)) {
    error.value = t('{name} is shown only when {first} is filled in. Restore {first} first.', { name, first })
    return
  }
  busy.value = 'restore'
  try {
    const answer = await api.restoreField(c, name)
    if (isOpen(c)) fieldKey.value = name
    take(c, answer, (now) => [...now, toDraft(answer).find((f) => f.name === name)!])
    toast.success(t('Field restored'))
  } catch (e) {
    refuse(e, c)
  } finally {
    busy.value = ''
  }
}

// --- create, rename and delete a component --------------------------------------------------
const form = reactive({ open: false, renaming: false, name: '', kind: 'nestable' as ComponentKind, tried: false, warned: false, error: '', busy: false })
const formError = computed(() => {
  if (!form.tried) return ''
  const why = componentNameProblem(form.name, components.value.map((c) => c.name), form.renaming ? current.value?.name : '', form.kind === 'global' ? GLOBAL_NAME : undefined)
  if (why === 'taken') return t('The project already has a component with this name.')
  if (why === 'shape' && form.kind === 'global') return t('Start with a letter; then letters, digits, - and _ only.')
  return why ? nameMessage(why) : ''
})
function startCreate() {
  Object.assign(form, { open: true, renaming: false, name: '', kind: 'nestable', tried: false, warned: false, error: '', busy: false })
}
function startRename() {
  Object.assign(form, { open: true, renaming: true, name: current.value!.name, kind: current.value!.kind, tried: false, warned: false, error: '', busy: false })
}
async function submit() {
  form.tried = true
  form.error = ''
  if (formError.value) return
  const name = form.name.trim()
  if (form.renaming && name === current.value!.name) {
    form.open = false
    return
  }
  // Renaming changes what the site asks for: the warning takes a second click.
  if (form.renaming && !form.warned) {
    form.warned = true
    return
  }
  form.busy = true
  try {
    if (form.renaming) {
      await api.rename(current.value!, name)
      track('component.renamed')
      toast.success(t('Component renamed'))
    } else {
      await api.create(name, form.kind)
      track('component.created', { kind: form.kind })
      toast.success(t('Component created'))
    }
    form.open = false
    onlyUnused.value = false
    components.value = await api.list()
    choose(name)
  } catch (e) {
    const err = apiError(e)
    form.error = err.status === 409 ? t('The project already has a component with this name.') : errorText(t, err)
  } finally {
    form.busy = false
  }
}
// "Component or content type" in the New menu opens the dialog (US-R202).
watch(
  [() => shell.newComponent.value, loading],
  ([asked, wait]) => {
    if (!asked || wait) return
    shell.newComponent.value = false
    if (canEdit.value) startCreate()
  },
  { immediate: true },
)

const deleting = reactive({ open: false, busy: false })
const inUse = computed(() => !!current.value?.usage && (current.value.usage.fields.length > 0 || current.value.usage.documents > 0))
function askDelete() {
  clearErrors()
  if (inUse.value) {
    track('component.delete_refused')
    error.value = t('A component that is used cannot be deleted. Fields that use it: {fields}. Documents: {documents}.', {
      fields: current.value!.usage!.fields.length,
      documents: current.value!.usage!.documents,
    })
    return
  }
  deleting.open = true
}
async function remove() {
  const c = opened.value!.component
  deleting.busy = true
  try {
    await api.remove(c.id)
    track('component.deleted')
    toast.success(t('Component deleted'))
    components.value = await api.list()
    show(groups.value[0]?.items[0])
    await router.replace({ query: { ...route.query, tab: current.value?.name } })
  } catch (e) {
    refuse(e, c)
  } finally {
    deleting.open = false
    deleting.busy = false
  }
}
</script>

<template>
  <GTStack as="section" class="cs" :aria-label="t('Components')">
    <GTCluster as="header" align="start" justify="between">
      <p class="cs__lede">{{ t('This project\'s content types and the components that go inside them') }}</p>
      <GTButton v-if="canEdit && components.length" variant="primary" @click="startCreate"><GTIcon name="plus" size="sm" aria-hidden="true" /> {{ t('New component') }}</GTButton>
    </GTCluster>

    <GTAlert v-if="loadError" variant="error" role="alert">
      {{ loadError }}
      <GTButton variant="link" size="sm" @click="load">{{ t('Try again') }}</GTButton>
    </GTAlert>
    <GTCluster v-else-if="loading" as="p" gap="sm" class="cs__lede" role="status"><GTSpinner size="sm" :aria-label="t('Loading…')" /> {{ t('One moment…') }}</GTCluster>
    <GTEmptyState v-else-if="!components.length" :heading-level="3" :title="t('No components yet')" :text="canEdit ? t('Create the first one.') : ''">
      <GTButton v-if="canEdit" variant="primary" @click="startCreate">{{ t('New component') }}</GTButton>
    </GTEmptyState>

    <div v-else class="cs__two">
      <div class="cs__side">
        <GTCheckbox v-if="unused || onlyUnused" :model-value="onlyUnused" name="only-unused" :label="t('Only unused ({n})', { n: unused })" @update:model-value="filterUnused" />
        <nav class="cs__list" :aria-label="t('Components')">
          <p v-if="!groups.length" class="cs__muted cs__none">{{ t('Every component is used') }}</p>
          <section v-for="g in groups" :key="g.value" :aria-label="g.label">
            <h3 class="cs__kind">{{ g.label }}</h3>
            <ul>
              <li v-for="c in g.items" :key="c.id">
                <button type="button" class="cs__item" :class="{ 'cs__item--on': c.id === current?.id }" :aria-current="c.id === current?.id ? 'true' : undefined" @click="choose(c.name)">
                  <GTIcon :name="g.icon" size="sm" aria-hidden="true" />
                  <span class="cs__name">{{ c.name }}</span>{{ ' ' }}
                  <span v-if="c.usage?.unused" class="cs__muted cs__unused">{{ t('Unused') }}</span>
                </button>
              </li>
            </ul>
          </section>
        </nav>
      </div>

      <div v-if="current" class="cs__panel">
        <GTCluster align="center" gap="sm">
          <GTIcon :name="kindOf(current.kind).icon" size="sm" aria-hidden="true" />
          <h3 class="cs__title">{{ current.name }}</h3>
          <span class="cs__muted">{{ kindOf(current.kind).label }}</span>
          <GTBadge v-if="dirty" variant="neutral" size="sm">{{ t('Unsaved changes') }}</GTBadge>
          <span class="cs__sp" />
          <template v-if="canEdit">
            <GTButton variant="outlined" size="sm" :disabled="dirty || !!busy" :title="dirty ? t('Save first') : undefined" @click="askDelete">{{ t('Delete') }}</GTButton>
            <GTButton variant="outlined" size="sm" :disabled="dirty || !!busy" :title="dirty ? t('Save first') : undefined" @click="startRename">{{ t('Rename') }}</GTButton>
            <GTButton variant="primary" size="sm" :disabled="!dirty || !!busy" :loading="busy === 'save'" @click="save">{{ t('Save') }}</GTButton>
          </template>
        </GTCluster>
        <p class="cs__used">
          <template v-if="usedBy.length">
            {{ t('Used by') }}
            <template v-for="(u, i) in usedBy" :key="u.ref">
              <template v-if="i">, </template>
              <button type="button" class="cs__ref" @click="choose(u.component, u.field)">{{ u.ref }}</button>
            </template>
            <span aria-hidden="true"> · </span>
          </template>
          <template v-if="current.usage?.documents">{{ current.usage.documents === 1 ? t('In {n} document', { n: 1 }) : t('In {n} documents', { n: current.usage.documents }) }}</template>
          <template v-else-if="usedBy.length">{{ t('In no documents') }}</template>
          <template v-else>{{ t('Not used') }}</template>
        </p>

        <GTAlert v-if="error" variant="error" role="alert">
          {{ error }}
          <GTButton v-if="stale" variant="link" size="sm" @click="reload">{{ t('Load it again') }}</GTButton>
          <ul v-if="problems.length" class="cs__problems">
            <li v-for="(p, i) in problems" :key="i">
              <button v-if="p.field" type="button" class="cs__ref" @click="fieldKey = draft.find((f) => f.name === p.field)?.key ?? fieldKey">{{ p.field }}</button>
              {{ p.message }}
            </li>
          </ul>
        </GTAlert>

        <div class="cs__fields">
          <div class="cs__fieldlist">
            <p v-if="!draft.length" class="cs__muted cs__none">{{ t('No fields yet') }}</p>
            <!-- A list of its own for each component: the rows of the last one would stay a moment. -->
            <FieldList :key="current.id" :fields="draft" :selected="field?.key ?? ''" :can-edit="canEdit" @select="(k) => (fieldKey = k)" @move="move" />
            <button v-if="canEdit" type="button" class="rz-addrow cs__add" @click="startAdd"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('Add field') }}</button>
            <p v-if="canEdit" class="cs__note"><GTIcon name="info-circle" size="sm" aria-hidden="true" /><span>{{ t('Drag to change the order editors see. A change takes effect at once, with no new release') }}</span></p>
            <p v-if="current.kind === 'global'" class="cs__note"><GTIcon name="info-circle" size="sm" aria-hidden="true" /><span>{{ t('A global component is edited in Global settings, not as a page') }}</span></p>
            <details v-if="removed.length && canEdit" class="cs__removed">
              <summary>{{ t('Deleted fields ({n})', { n: removed.length }) }}</summary>
              <ul>
                <li v-for="f in removed" :key="f.name">
                  <code>{{ f.name }}</code>
                  <GTButton variant="link" size="sm" :aria-label="t('Restore {name}', { name: f.name })" :disabled="!!busy" @click="restore(f.name)">{{ t('Restore') }}</GTButton>
                </li>
              </ul>
            </details>
          </div>
          <FieldSettings
            v-if="field"
            class="cs__settings"
            :draft="draft"
            :field="field"
            :component="opened!.component"
            :types="types"
            :components="components"
            :lists="lists"
            :project-alt="projectAlt"
            :can-edit="canEdit"
            :busy="!!busy"
            :errors="errors"
            :values="stored.values"
            @change="change"
            @type="changeType"
            @duplicate="startCopy"
            @remove="askDrop"
          />
        </div>
      </div>
    </div>

    <GTModal v-model:open="form.open" :title="form.renaming ? t('Rename component') : t('New component')">
      <GTStack as="form" @submit.prevent="submit">
        <GTAlert v-if="form.error" variant="error" role="alert">{{ form.error }}</GTAlert>
        <GTInput v-model="form.name" :label="t('Technical name')" name="component-name" block required :error-text="formError" @input="form.warned = false" />
        <GTRadioGroup v-if="!form.renaming" v-model="form.kind" :label="t('Kind')" name="component-kind" :options="kinds.map((k) => ({ value: k.value, label: k.about }))" />
        <GTAlert v-if="form.renaming && form.warned" variant="warning" role="alert">
          {{ t('The site reads this component by name. Documents that follow the new name: {n}. Change the site as well, or it will stop finding it.', { n: current?.usage?.documents ?? 0 }) }}
        </GTAlert>
      </GTStack>
      <template #footer>
        <GTButton variant="outlined" @click="form.open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" :loading="form.busy" @click="submit">{{ form.renaming ? (form.warned ? t('Rename anyway') : t('Rename')) : t('Create') }}</GTButton>
      </template>
    </GTModal>

    <GTModal v-model:open="adding.open" :title="adding.copyOf ? t('Duplicate field') : t('Add field')">
      <GTStack as="form" @submit.prevent="add">
        <GTInput v-model="adding.name" :label="t('Name')" name="new-field-name" block required :error-text="addingError" />
        <template v-if="!adding.copyOf">
          <GTSelect placeholder="" v-model="adding.type" :label="t('Type')" name="new-field-type" :options="offered" />
          <GTSelect
            v-if="asksComponent"
            v-model="adding.component"
            name="new-field-component"
            required
            :label="t('Component')"
            :placeholder="t('Choose a component')"
            :options="nestable.map((name) => ({ value: name, label: name }))"
            :help-text="nestable.length ? undefined : t('Create a nestable or universal component first')"
            :error-text="componentError"
          />
          <GTCheckbox v-model="adding.required" name="new-field-required" :label="t('Required')" />
          <GTCheckbox v-if="addingInfo?.translatable" v-model="adding.i18n" name="new-field-i18n" :label="t('Translated')" />
        </template>
        <p v-else class="cs__muted">{{ t('The copy has the same type, rules and display. No values are copied') }}</p>
      </GTStack>
      <template #footer>
        <GTButton variant="outlined" @click="adding.open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" @click="add">{{ adding.copyOf ? t('Duplicate') : t('Add') }}</GTButton>
      </template>
    </GTModal>

    <ConfirmDialog
      action="delete_field"
      v-model:open="dropping.open"
      :title="t('Delete the field {name}?', { name: dropping.name })"
      :message="dropping.message"
      :confirm-label="t('Delete field')"
      :cancel-label="t('Cancel')"
      :loading="dropping.busy"
      destructive
      @confirm="drop"
    />
    <ConfirmDialog
      action="delete_component"
      v-model:open="deleting.open"
      :title="t('Delete the component {name}?', { name: current?.name ?? '' })"
      :message="t('No field and no document uses it. It cannot be restored.')"
      :confirm-label="t('Delete')"
      :cancel-label="t('Cancel')"
      :loading="deleting.busy"
      destructive
      @confirm="remove"
    />
    <ConfirmDialog
      action="rename_fields"
      v-model:open="askRename"
      :title="t('Rename fields?')"
      :message="renamesSay"
      :confirm-label="t('Save')"
      :cancel-label="t('Cancel')"
      @confirm="send()"
    />
    <FieldChangeDialog
      v-model:open="changing.open"
      :changes="changing.changes"
      :fills="changing.fills"
      :components="components"
      :main="main"
      :also="renames.length && !changing.fills.length ? renamesSay : ''"
      :again="changing.again"
      :reading="changing.reading"
      :loading="busy === 'save'"
      @confirm="confirmChange"
      @more="showMore"
    />
    <RemoveChoicesDialog
      v-model:open="removing.open"
      :fields="removing.fields"
      :name-of="choiceName"
      :again="removing.again"
      :loading="busy === 'save'"
      @confirm="(removed) => send({ removed })"
    />
    <ConfirmDialog
      action="leave"
      :open="!!next"
      :title="t('Leave without saving?')"
      :message="t('Your changes in {name} are not saved.', { name: current?.name ?? '' })"
      :confirm-label="t('Leave')"
      :cancel-label="t('Stay')"
      destructive
      @update:open="(v: boolean) => { if (!v) next = null }"
      @confirm="openComponent(next!.name, next!.field)"
    />
  </GTStack>
</template>

<style scoped>
.cs {
  max-width: 1120px;
  margin-inline: auto;
}
.cs__lede {
  margin: 0;
  color: var(--rz-text-muted);
}
.cs__two {
  display: flex;
  gap: var(--space-lg, 24px);
  align-items: flex-start;
}
.cs__side {
  width: 220px;
  flex: none;
  display: flex;
  flex-direction: column;
  gap: var(--space-sm, 8px);
}
.cs__list {
  padding: 4px;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
  background: var(--rz-surface);
}
.cs__list ul,
.cs__removed ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.cs__list li,
.cs__removed li {
  margin: 0;
}
.cs__kind {
  margin: 0;
  padding: 8px 8px 4px;
  color: var(--rz-text-muted);
  font-size: 0.87em;
  font-weight: 500;
}
.cs__item {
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
.cs__item:hover {
  background: var(--rz-bg-subtle);
}
.cs__item--on,
.cs__item--on:hover {
  background: var(--rz-selection-soft);
  color: var(--rz-ink);
}
.cs__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.cs__unused {
  font-size: 0.87em;
}
.cs__item--on .cs__unused {
  color: inherit;
}
.cs__muted {
  color: var(--rz-text-muted);
}
.cs__none {
  margin: 0;
  padding: 8px;
}
.cs__panel {
  flex: 1;
  min-width: 0;
  padding: var(--space-lg, 20px);
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
  background: var(--rz-surface);
}
.cs__title {
  margin: 0;
}
.cs__sp {
  flex: 1;
}
.cs__used {
  margin: 4px 0 0;
  color: var(--rz-text-muted);
  font-size: 0.92em;
}
.cs__ref {
  padding: 0;
  border: 0;
  background: none;
  color: var(--rz-text);
  font-family: var(--rz-font-mono);
  font-size: 0.95em;
  text-decoration: underline;
  cursor: pointer;
}
.cs__problems {
  margin: 4px 0 0;
  padding-left: 1.2em;
}
.cs__fields {
  display: flex;
  gap: 16px;
  margin-top: 16px;
  align-items: flex-start;
}
.cs__fieldlist {
  width: 304px;
  flex: none;
}
.cs__settings {
  flex: 1;
  min-width: 0;
  padding-left: 16px;
  border-left: 1px solid var(--rz-border);
}
.cs__add {
  margin-top: 8px;
}
.cs__item:focus-visible,
.cs__add:focus-visible,
.cs__ref:focus-visible {
  outline: 2px solid var(--rz-focus);
  outline-offset: 1px;
}
.cs__note {
  display: flex;
  gap: 8px;
  margin: 12px 0 0;
  color: var(--rz-text-muted);
  font-size: 0.92em;
}
.cs__removed {
  margin-top: 12px;
}
.cs__removed summary {
  cursor: pointer;
}
.cs__removed li {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
@media (max-width: 1100px) {
  .cs__fields {
    flex-direction: column;
  }
  .cs__fieldlist {
    width: 100%;
  }
  .cs__settings {
    width: 100%;
    padding: 16px 0 0;
    border-left: 0;
    border-top: 1px solid var(--rz-border);
  }
}
@media (max-width: 720px) {
  .cs__two {
    flex-direction: column;
  }
  .cs__side,
  .cs__panel {
    width: 100%;
  }
}
</style>
