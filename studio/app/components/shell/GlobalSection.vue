<script setup lang="ts">
// Global settings (US-R150–R156): one place for everything that is not a page.
// Its tabs are the project's global components, the general settings first and
// then the navigations, each with its one document and a lamp for its state. A
// navigation component gets a table of items; any other gets its fields. Every
// change is a draft until Publish, the same as a page, with history and Discard
// changes.
//
// The tab is in the address (?tab=), so it survives a reload. Leaving a tab or
// the window with unsaved changes asks first.
import { GTAlert, GTButton, GTCluster, GTEmptyState, GTIcon, GTInput, GTModal, GTSpinner, GTStack, GTTabPanel, GTTabs, useToast } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import ConflictDialog from '~/components/editor/ConflictDialog.vue'
import ComponentPanel from '~/components/editor/ComponentPanel.vue'
import EditorHistoryPanel from '~/components/editor/HistoryPanel.vue'
import PublishButton from '~/components/editor/PublishButton.vue'
import UndoButtons from '~/components/editor/UndoButtons.vue'
import NavigationEditor from '~/components/globals/NavigationEditor.vue'
import ShellStatusLamp from '~/components/shell/StatusLamp.vue'
import LanguageSelect from '~/components/editor/LanguageSelect.vue'
import { useBodyProblems } from '~/composables/useBodyProblems'
import { useComponentEditor } from '~/composables/useComponentEditor'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { useTimeZone } from '~/composables/useTimeZone'
import { useEditorHistory } from '~/composables/useEditorHistory'
import type { Field } from '~/composables/useResonans'
import { useSiteNote } from '~/composables/useSiteNote'
import { holdsComponents, withKeys } from '~/utils/editor/componentTree'
import { fateOfChanges, nothingToDiscard } from '~/utils/editor/discard'
import { apiError } from '~/utils/editor/errors'
import { errorText } from '~/utils/errorText'
import { lampFor } from '~/utils/editor/status'
import type { Member } from '~/utils/editor/types'
import { problemText } from '~/utils/components'
import { componentNameProblem, formFields, globalLabel, itemsOf, navigationField, pickTab, tabOrder, type Global, type NavItem } from '~/utils/globals'
import { GLOBAL_NAME } from '~/utils/names'
import { track } from '~/utils/telemetry'
import { atLeast } from '~/utils/workspace'

const { t } = useT()
const toast = useToast()
const route = useRoute()
const router = useRouter()
const shell = useShell()
const ws = useWorkspace()
const api = useGlobals()
const { editor, schema, documentProblems } = useResonans()

// In development mode there is no role, so everything is offered; the server
// still decides.
const canEdit = computed(() => !ws.role.value || atLeast(ws.role.value, 'editor'))
const canPublish = computed(() => !ws.role.value || atLeast(ws.role.value, 'publisher'))
// A developer adds a navigation; renaming or removing one changes what the site
// can ask for.
const canAdd = computed(() => !ws.role.value || atLeast(ws.role.value, 'developer'))
const canAdmin = computed(() => !ws.role.value || atLeast(ws.role.value, 'admin'))

const globals = ref<Global[]>([])
const loading = ref(true)
const loadError = ref('')
const members = ref<Member[]>([])
const blockDefs = ref<Awaited<ReturnType<typeof schema>>['blocks']>([])

async function loadList() {
  globals.value = tabOrder(await api.list())
}

// --- the tab ----------------------------------------------------------------
const tab = computed(() => pickTab(globals.value, route.query.tab))
const current = computed(() => globals.value.find((g) => g.component.name === tab.value))
const draftApi = api.draftApi()
const model = () => ({ fields: fields.value, components: blockDefs.value })
const ed = useDraftEditor(t, draftApi, () => tab.value, (b) => withKeys(b, model()))
const body = computed(() => ed.current.value.body)

onMounted(async () => {
  try {
    // The components first: they say where in a global there are any.
    blockDefs.value = await schema().then((s) => s.blocks).catch(() => [])
    await loadList()
    track('global.opened', { components: globals.value.length })
    if (tab.value) await ed.load()
  } catch (e) {
    loadError.value = errorText(t, e)
  } finally {
    loading.value = false
  }
  members.value = await editor.members().catch(() => [])
})

// The window asks before closing with unsaved changes.
watch(ed.dirty, (d) => (shell.overlayDirty.value = d), { immediate: true })
onBeforeUnmount(() => (shell.overlayDirty.value = false))

// A tab's lamp follows its document as it is saved and published.
watch(ed.doc, (d) => {
  const g = current.value
  if (d && g) g.document = d
})

// The rules the saved draft breaks, read when a tab opens and after every save
// (US-R209), the same as on a page.
watch(
  () => [ed.doc.value?.id, ed.doc.value?.version] as const,
  async ([of, version]) => {
    if (!of || !version) return
    const found = await documentProblems(of).catch(() => null)
    if (found && of === ed.doc.value?.id && version === ed.doc.value.version) ed.problems.value = found
  },
)

// A tab is known by its component's id: a rename does not change it.
const tabs = computed(() =>
  globals.value.map((g) => ({ id: g.component.id, label: globalLabel(g), icon: g.navigation ? 'menu' : 'sliders-horizontal' })),
)
const byId = (id: string) => globals.value.find((g) => g.component.id === id)!

// Leaving a tab with unsaved changes waits for the answer to a question.
const leaving = ref(false)
let answer: (leave: boolean) => void = () => {}
function mayLeave(): boolean | Promise<boolean> {
  if (!ed.dirty.value) return true
  leaving.value = true
  return new Promise((resolve) => (answer = resolve))
}
function leave(yes: boolean) {
  leaving.value = false
  answer(yes)
}
async function openTab(name: string) {
  await router.replace({ query: { ...route.query, tab: name } })
  ed.problems.value = []
  ed.notice.value = null
  panel.select('')
  await ed.load()
}

const lamp = (id: string) => {
  const g = byId(id)
  // A new name the site does not use yet is a change to publish (US-R154).
  const l = lampFor(t, g.component.liveName ? 'changed' : g.document.status)
  return { state: l.state, label: g.document.version === 0 ? t('Not saved yet') : l.label }
}

// --- fields -----------------------------------------------------------------
// Translated fields show one language at a time, chosen in the language menu.
const fields = computed(() => (current.value ? formFields(current.value.component) : []))
const hasTranslated = (list: Field[]) => list.some((f) => f.i18n)
const translated = computed(() => hasTranslated(fields.value) || (fields.value.some(holdsComponents) && blockDefs.value.some((b) => hasTranslated(b.fields))))
const { language, load: loadLanguages } = useContentLanguages()
const { load: loadZone } = useTimeZone()
onMounted(() => Promise.all([loadLanguages(), loadZone()]))

const panel = useComponentEditor(ed, { model, canEdit: () => canEdit.value, locale: () => language.value })
const history = useEditorHistory(ed, panel)
useBodyProblems({ type: () => (ed.doc.value ? tab.value : ''), body: () => body.value, canEdit: () => canEdit.value })

const navField = computed(() => (current.value ? navigationField(current.value.component) : undefined))
const items = computed(() => (navField.value ? itemsOf(body.value[navField.value]) : []))
function setItems(next: NavItem[]) {
  if (navField.value) panel.setField(navField.value, next)
}

// --- save, publish, discard, restore ---------------------------------------------
const saved = computed(() => (ed.doc.value?.version ?? 0) > 0)
const component = () => ({ component: tab.value })
// What the buttons offer, and the shortcuts with them (US-R106).
const maySave = computed(() => !!current.value && canEdit.value && ed.dirty.value && !ed.busy.value)
const mayPublish = computed(() => !!current.value && canEdit.value && canPublish.value && !ed.busy.value)

async function save() {
  const was = ed.dirty.value
  if ((await ed.save()) && was) track('global.draft_saved', component())
}
const publish = () => ed.publish()
useEditorCommands().register({
  save: () => { if (maySave.value) void save() },
  publish: () => { if (mayPublish.value) void publish() },
  ...history.keys,
}, canPublish)
// Discard changes is under the arrow of Publish, as on a page (US-R135).
const more = computed(() => {
  const why = ed.doc.value ? nothingToDiscard(t, ed.doc.value, ed.dirty.value) : ''
  return [{ items: [{ label: t('Discard changes'), value: 'discard', icon: 'undo', disabled: !!why || !!ed.busy.value, hint: why }] }]
})
const askDiscard = ref(false)
async function discard() {
  askDiscard.value = false
  await ed.discard()
}
// Someone else saved the same settings (US-R155): their version, or mine on top.
async function settle(keep: 'mine' | 'theirs') {
  await ed.resolveConflict(keep)
  ed.notice.value = null
}
async function restore(version: number) {
  await ed.restore(version)
}

const noteOfSite = useSiteNote()
const DONE = { published: 'global.published', discarded: 'global.changes_discarded', restored: 'global.version_restored' } as const
// Notices say what happened as a toast, the same words as the page editor.
watch(ed.notice, (n) => {
  if (n?.kind !== 'success') return
  toast.success(n.text)
  ed.notice.value = null
  if (n.did) track(DONE[n.did], component())
  if (n.did === 'published') void noteOfSite(ed.doc.value?.type ?? '').then((note) => note && toast.info(note))
  // Published, the site finds it by its new name.
  if (n.did === 'published' && current.value) delete current.value.component.liveName
})

// --- add and rename a navigation -------------------------------------------------
const names = computed(() => globals.value.map((g) => g.component.name))
const nameForm = reactive({ open: false, renaming: false, name: '', tried: false, warned: false, error: '', busy: false })

function startAdd() {
  Object.assign(nameForm, { open: true, renaming: false, name: '', tried: false, warned: false, error: '', busy: false })
}
function startRename() {
  Object.assign(nameForm, { open: true, renaming: true, name: tab.value, tried: false, warned: false, error: '', busy: false })
}

const nameError = computed(() => {
  if (!nameForm.tried) return ''
  const why = componentNameProblem(nameForm.name, names.value, nameForm.renaming ? tab.value : '', GLOBAL_NAME)
  if (why === 'empty') return t('Enter a name.')
  if (why === 'shape') return t('Start with a letter; then letters, digits, - and _ only.')
  if (why === 'taken') return t('The project already has a component with this name.')
  return ''
})

async function submitName() {
  nameForm.tried = true
  nameForm.error = ''
  if (nameError.value) return
  const name = nameForm.name.trim()
  if (nameForm.renaming && name === tab.value) {
    nameForm.open = false
    return
  }
  // Renaming changes what the site asks for: the warning takes a second click.
  if (nameForm.renaming && !nameForm.warned) {
    nameForm.warned = true
    return
  }
  nameForm.busy = true
  try {
    if (nameForm.renaming) {
      await api.rename(tab.value, name)
      track('global.navigation_renamed', { component: name })
      toast.success(t('Navigation renamed'))
    } else {
      await api.addNavigation(name)
      track('global.navigation_created', { component: name })
      toast.success(t('Navigation added'))
    }
    nameForm.open = false
    await loadList()
    // A renamed tab has nothing unsaved; a new one may be opened from one that has.
    if (nameForm.renaming || (await mayLeave())) await openTab(name)
  } catch (e) {
    const err = apiError(e)
    nameForm.error = err.status === 409 ? t('The project already has a component with this name.') : errorText(t, err)
  } finally {
    nameForm.busy = false
  }
}

// --- remove a navigation --------------------------------------------------------
const removing = reactive({ open: false, busy: false, error: '' })
function askRemove() {
  Object.assign(removing, { open: true, busy: false, error: '' })
}
async function removeNavigation() {
  const name = tab.value
  removing.busy = true
  removing.error = ''
  try {
    await api.removeNavigation(name)
    track('global.navigation_removed', { component: name })
    toast.success(t('Navigation removed'))
    removing.open = false
    ed.clear()
    globals.value = globals.value.filter((g) => g.component.name !== name)
    if (globals.value[0]) await openTab(globals.value[0].component.name)
  } catch (e) {
    const err = apiError(e)
    const { fields } = (err.data.usage ?? {}) as { fields?: string[] }
    removing.error = fields?.length
      ? t('{fields} can still hold this navigation. Change it in Components first.', { fields: fields.join(', ') })
      : errorText(t, err)
  } finally {
    removing.busy = false
  }
}

function openComponents() {
  void shell.openSection('components')
}
</script>

<template>
  <GTStack as="section" class="gs" :aria-label="t('Global settings')">
    <GTCluster as="header" align="start" justify="between" class="gs__head">
      <div>
        <h2 class="gs__title">{{ t('Global settings') }}</h2>
        <p class="gs__lede">{{ t('Everything for the whole site. Not a page, so it never shows up among the pages') }}</p>
      </div>
      <GTCluster v-if="current && canEdit" gap="sm">
        <UndoButtons :can-undo="ed.canUndo.value" :can-redo="ed.canRedo.value" @undo="history.undo()" @redo="history.redo()" />
        <GTButton variant="outlined" raised :loading="ed.busy.value === 'save'" :disabled="!maySave" @click="save">{{ t('Save') }}</GTButton>
        <PublishButton :groups="more" :can-publish="canPublish" :loading="ed.busy.value === 'publish'" :disabled="!mayPublish" @publish="publish" @select="askDiscard = true" />
      </GTCluster>
    </GTCluster>

    <GTAlert v-if="loadError" variant="error" role="alert">{{ loadError }}</GTAlert>
    <GTCluster v-else-if="loading" as="p" gap="sm" class="gs__wait" role="status"><GTSpinner size="sm" :aria-label="t('Loading…')" /> {{ t('One moment…') }}</GTCluster>

    <GTEmptyState
      v-else-if="!globals.length"
      :heading-level="3"
      :title="t('No global components yet')"
      :text="t('The tabs are this project\'s global components, defined in Components. Add a global component and it gets a tab here')"
    >
      <GTCluster v-if="canAdd" gap="sm" justify="center">
        <GTButton variant="primary" @click="openComponents">{{ t('Open Components') }}</GTButton>
        <GTButton variant="outlined" @click="startAdd">{{ t('Add navigation') }}</GTButton>
      </GTCluster>
    </GTEmptyState>

    <GTTabs
      v-else
      class="gs__tabs"
      orientation="vertical"
      variant="pill"
      :tabs="tabs"
      :model-value="current?.component.id"
      :before-change="mayLeave"
      :aria-label="t('Global settings')"
      @update:model-value="(id) => openTab(byId(id).component.name)"
    >
      <template #trailing="{ tab: { id } }"><ShellStatusLamp v-bind="lamp(id)" /></template>
      <template #after-list>
        <button v-if="canAdd" type="button" class="rz-addrow" @click="startAdd">
          <GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('Add navigation') }}
        </button>
      </template>

      <GTTabPanel v-for="{ id } in tabs" :id="id" :key="id" class="gs__panel">
        <GTCluster v-if="ed.busy.value === 'load'" as="p" gap="sm" class="gs__wait" role="status"><GTSpinner size="sm" :aria-label="t('Loading…')" /> {{ t('One moment…') }}</GTCluster>
        <GTStack v-else-if="current" gap="md">
          <GTCluster align="center" gap="sm" class="gs__panelhead">
            <h3 class="gs__name">{{ globalLabel(current) }}</h3>
            <span v-if="current.navigation" class="gs__mono gs__muted">{{ t('navigation') }}</span>
            <span class="gs__sp" />
            <LanguageSelect v-if="translated" />
            <template v-if="current.navigation && canAdmin">
              <GTButton variant="outlined" size="sm" raised :disabled="ed.dirty.value" :title="ed.dirty.value ? t('Save first') : undefined" @click="startRename">{{ t('Rename') }}</GTButton>
              <GTButton variant="outlined" size="sm" raised :disabled="!!ed.busy.value" @click="askRemove">{{ t('Remove navigation') }}</GTButton>
            </template>
          </GTCluster>

          <GTAlert v-if="current.component.liveName" variant="info">
            {{ t('The site still finds this as "{old}". It answers to "{name}" once you publish.', { old: current.component.liveName, name: current.component.name }) }}
          </GTAlert>
          <GTAlert v-if="ed.refused.value" variant="warning">{{ t('You can no longer change this. Your changes are kept on screen.') }}</GTAlert>
          <GTAlert v-if="ed.notice.value" :variant="ed.notice.value.kind" dismissible :close-label="t('Close')" @close="ed.notice.value = null">
            {{ ed.notice.value.text }}
          </GTAlert>
          <GTAlert v-if="ed.problems.value.length" variant="warning" :heading="t('Fix this before publishing')">
            <ul class="gs__problems">
              <li v-for="(p, i) in ed.problems.value" :key="i">{{ problemText(t, p, { fields: current.component.fields, components: blockDefs, body }) }}</li>
            </ul>
          </GTAlert>

          <ComponentPanel
            v-if="fields.length"
            :key="tab"
            :editor="panel"
            :fields="fields"
            :title="globalLabel(current)"
            :heading-level="4"
          />

          <template v-if="navField">
            <NavigationEditor :name="current.component.name" :items="items" :can-edit="canEdit" @update:items="setItems" />
            <p class="gs__note"><GTIcon name="info-circle" size="sm" aria-hidden="true" />{{ t('Items link to pages, so a renamed page keeps its place in the menu') }}</p>
          </template>

          <details v-if="saved" class="gs__history">
            <summary>{{ t('History') }}</summary>
            <EditorHistoryPanel
              :document-id="ed.doc.value!.id"
              :version="ed.doc.value!.version"
              :status="ed.doc.value!.status"
              :can-edit="canEdit"
              :members="members"
              :fetch="(before, limit) => api.history(tab, before, limit)"
              @restore="restore"
            />
          </details>
        </GTStack>
      </GTTabPanel>
    </GTTabs>

    <p v-if="globals.length" class="gs__note">
      <GTIcon name="info-circle" size="sm" aria-hidden="true" />{{ t('The tabs are this project\'s global components, defined in Components. Add a global component and it gets a tab here') }}
    </p>

    <GTModal v-model:open="nameForm.open" :title="nameForm.renaming ? t('Rename navigation') : t('Add navigation')">
      <GTStack as="form" @submit.prevent="submitName">
        <GTAlert v-if="nameForm.error" variant="error" role="alert">{{ nameForm.error }}</GTAlert>
        <GTInput
          v-model="nameForm.name"
          :label="t('Name')"
          name="name"
          block
          required
          :placeholder="nameForm.renaming ? undefined : 'Sidebar'"
          :help-text="nameForm.renaming ? t('The site asks for the navigation by this name in the delivery API') : t('A new navigation component. The site asks for it by name in the delivery API')"
          :error-text="nameError"
          @input="nameForm.warned = false"
        />
        <GTAlert v-if="nameForm.renaming && nameForm.warned" variant="warning" role="alert">
          {{ t('The site asks for this navigation by name. Change the site as well, or it will stop finding it.') }}
        </GTAlert>
      </GTStack>
      <template #footer>
        <GTButton variant="outlined" @click="nameForm.open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" :loading="nameForm.busy" @click="submitName">
          {{ nameForm.renaming ? (nameForm.warned ? t('Rename anyway') : t('Rename')) : t('Add') }}
        </GTButton>
      </template>
    </GTModal>

    <ConfirmDialog
      action="leave"
      :open="leaving"
      :title="t('Leave without saving?')"
      :message="t('Your changes in {name} are not saved.', { name: tab })"
      :confirm-label="t('Leave')"
      :cancel-label="t('Stay')"
      destructive
      @update:open="(v: boolean) => { if (!v) leave(false) }"
      @confirm="leave(true)"
    />
    <ConflictDialog :conflict="ed.conflict.value" :members="members" :title="t('This changed while you edited it')" @resolve="settle" />
    <ConfirmDialog
      action="discard"
      v-model:open="askDiscard"
      :title="t('Discard changes?')"
      :message="`${t('The draft goes back to what is published.')} ${ed.doc.value ? fateOfChanges(t, ed.doc.value, ed.dirty.value) : ''}`"
      :confirm-label="t('Discard changes')"
      :cancel-label="t('Cancel')"
      destructive
      @confirm="discard"
    />
    <ConfirmDialog
      action="remove_navigation"
      v-model:open="removing.open"
      :title="t('Remove the navigation {name}?', { name: tab })"
      :message="t('A site that still asks for {name} gets nothing. Its items and its history are removed for good.', { name: tab })"
      :confirm-label="t('Remove navigation')"
      :cancel-label="t('Cancel')"
      :loading="removing.busy"
      destructive
      @confirm="removeNavigation"
    >
      <GTAlert v-if="removing.error" variant="error" role="alert">{{ removing.error }}</GTAlert>
    </ConfirmDialog>
  </GTStack>
</template>

<style scoped>
.gs {
  max-width: 976px;
  margin-inline: auto;
}
.gs__title {
  margin: 0;
}
.gs__lede,
.gs__wait {
  margin: var(--space-xs) 0 0;
  color: var(--rz-text-muted);
}
.gs__tabs {
  grid-template-columns: 220px minmax(0, 1fr);
  column-gap: var(--space-lg, 24px);
  row-gap: var(--space-sm, 8px);
  font-size: inherit;
}
/* No room for two columns: the tabs above the panel. */
@media (max-width: 47.99rem) {
  .gs__tabs {
    display: flex;
    flex-direction: column;
  }
}
.gs__tabs :deep(.gt-tabs__list) {
  gap: 2px;
}
.gs__tabs :deep(.gt-tabs__tab) {
  width: 100%;
  min-height: 32px;
  gap: var(--space-sm, 8px);
  padding: 4px 12px;
  border: 1px solid transparent;
  border-radius: var(--rz-radius-sm);
  font-size: inherit;
  font-weight: inherit;
}
.gs__tabs :deep(.gt-tabs__tab:hover) {
  background: var(--rz-surface);
}
.gs__tabs :deep(.gt-tabs__tab--active),
.gs__tabs :deep(.gt-tabs__tab--active:hover) {
  border-color: var(--rz-ink);
  background: var(--rz-selection-soft);
  color: var(--rz-ink);
}
.gs__panel {
  padding: var(--space-lg, 20px);
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
  background: var(--rz-surface);
}
.gs__panelhead {
  margin: 0;
}
.gs__name {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
}
.gs__sp {
  flex: 1;
}
.gs__mono {
  font-family: var(--rz-font-mono);
}
.gs__muted {
  color: var(--rz-text-muted);
}
.gs__problems {
  margin: 0;
  padding-left: 1.2em;
}
.gs__note {
  display: flex;
  align-items: center;
  gap: var(--space-xs, 6px);
  margin: 0;
  color: var(--rz-text-muted);
  font-size: 0.92em;
}
.gs__history summary {
  cursor: pointer;
  font-weight: 500;
}
</style>
