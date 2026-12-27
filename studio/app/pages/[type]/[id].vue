<script setup lang="ts">
// The editor (M6): Pages and Layers | the page itself | Edit, Info, Comments,
// History, JSON. Every edit is a draft (PUT /draft): nothing goes live until
// Publish (US-R130). Same editor for every content type.
//
// Visual mode shows the site in draft mode in the middle, updated live from the
// unsaved body. Selection works both ways: click an element on the page → its
// component and field are selected in Layers and the panel, and the other way
// round. Without it (?view=form) the panel has the room.
import { debounce } from '@grundtone/utils'
import ComponentPanel from '~/components/editor/ComponentPanel.vue'
import LayersPanel from '~/components/editor/LayersPanel.vue'
import LanguageSelect from '~/components/editor/LanguageSelect.vue'
import SideRail from '~/components/editor/SideRail.vue'
import { GTAlert, GTButton, GTConfirmDialog } from '@grundtone/vue'
import { useComponentEditor } from '~/composables/useComponentEditor'
import { useBodyProblems } from '~/composables/useBodyProblems'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { useEditorHistory } from '~/composables/useEditorHistory'
import { bodyToEnvelopePath, envelopeToBodyPath } from '~/utils/visualEditing'
import { errorText } from '~/utils/errorText'
import { atLeast } from '~/utils/workspace'
import { saveRefusal } from '~/utils/shell'
import { withKeys } from '~/utils/editor/componentTree'
import { focusField } from '~/utils/editor/focusField'
import type { Comment, Member, TreeItem } from '~/utils/editor/types'
import { fieldAt, MARK_EMPTY, problemText, type Problem } from '~/utils/components'

const { t } = useT()
const route = useRoute()
const router = useRouter()
const id = computed(() => route.params.id as string)
const { schema, deleteDocument, getPreviewSettings, previewEnvelope, editor, documentProblems } = useResonans()
const ws = useWorkspace()

const { data: sch } = await useAsyncData('schema-edit', () => schema())
const members = ref<Member[]>([])
onMounted(async () => { members.value = await editor.members().catch(() => []) })

// In development mode there is no role, so everything is offered; the server
// still decides (the same rule as the media library).
const canEdit = computed(() => !ws.role.value || atLeast(ws.role.value, 'editor'))
const canPublish = computed(() => !ws.role.value || atLeast(ws.role.value, 'publisher'))
const myId = computed(() => ws.me.value?.person.id ?? '')
const canResolve = (c: Comment) => canEdit.value || (!!myId.value && c.author === myId.value)

const fieldsOfType = (type?: string) => sch.value?.docTypes.find((d) => d.type === type)?.fields ?? []
const ed = useDraftEditor(t, editor, () => id.value, (b, d) => withKeys(b, { fields: fieldsOfType(d.type), components: sch.value?.blocks ?? [] }))
await useAsyncData(() => `draft-${id.value}`, () => ed.load().then(() => true), { watch: [id] })
const doc = computed(() => ed.doc.value)

/** What the page is called on screen. */
const title = computed(() => ed.current.value.title || t('Untitled'))
const docType = computed(() => sch.value?.docTypes.find((d) => d.type === doc.value?.type))
const typeLabel = (type: string) => {
  const words = type.replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase()
  return words.charAt(0).toUpperCase() + words.slice(1)
}
const blocksField = computed(() => docType.value?.fields.find((f) => f.type === 'blocks')?.name)
const body = computed(() => ed.current.value.body)
// The one language of the panel, the preview and the JSON (US-R120).
const { language: locale, main: mainLanguage, load: loadLanguages } = useContentLanguages()
onMounted(loadLanguages)
const components = useComponentEditor(ed, {
  model: () => ({ fields: fieldsOfType(doc.value?.type), components: sch.value?.blocks ?? [] }),
  canEdit: () => canEdit.value,
  locale: () => locale.value,
})

const history = useEditorHistory(ed, components)
useBodyProblems({ type: () => docType.value?.type ?? '', body: () => body.value, canEdit: () => canEdit.value })

// Leaving with unsaved changes warns first (US-R130).
const leave = useLeaveGuard(ed.dirty)

const tree = ref<{ reload: () => void } | null>(null)
watch(() => [doc.value?.status, doc.value?.title, doc.value?.schedule?.publishAt], () => tree.value?.reload())

// 🔴 DELETING MOVES TO A BIN, IT DOES NOT ERASE. So this asks once and says what
// actually happens: "can be restored" is the difference between a warning people
// read and one they click past. A published page needs a Publisher (C26).
const deleting = ref(false)
const askDelete = ref(false)
const canDelete = computed(() => (doc.value?.status === 'draft' ? canEdit.value : canPublish.value))
const deleteError = ref('')
const deleteTitle = computed(() => t('Move {title} to the Bin?', { title: doc.value?.title || t('Untitled') }))
async function remove() {
  if (!doc.value || deleting.value) return
  deleting.value = true
  try {
    await deleteDocument(doc.value.id)
    leave.release()
    await navigateTo('/content')
  } catch (e: unknown) {
    deleteError.value = t('Could not delete: {message}', { message: errorText(t, e) })
  } finally {
    deleting.value = false
    askDelete.value = false
  }
}

// The rules the saved draft breaks, read when the page opens and again after
// every save, so the list is there before anyone presses Publish (US-R209).
watch(
  () => [doc.value?.id, doc.value?.version] as const,
  async ([of, version]) => {
    if (!of) return
    const found = await documentProblems(of).catch(() => null)
    // Not over what a later save, or another page, has said since.
    if (found && of === doc.value?.id && version === doc.value.version) ed.problems.value = found
  },
  { immediate: true },
)

const problemContext = computed(() => ({ fields: fieldsOfType(doc.value?.type), components: sch.value?.blocks, body: body.value }))
const textOf = (p: Problem) =>
  problemText(t, p, problemContext.value)

async function duplicate() {
  if (!doc.value) return
  const copy = await editor.duplicate(doc.value.id)
  await navigateTo(`/${copy.type}/${copy.id}`)
}

// The empty required fields say so where they are (US-R132).
provide(MARK_EMPTY, computed(() => ed.problems.value.some((p) => p.rule === 'required')))

/** Whether broken rules stopped the last action; then the first is selected. */
function blocked(): boolean {
  const first = ed.notice.value?.kind === 'error' ? ed.problems.value[0] : undefined
  if (first?.path) void openProblem(first)
  return !!first
}

async function publish() {
  await ed.publish(publish)
  blocked()
}

async function onSchedule(at: Date, done: (ok: boolean) => void) {
  // Blocked by a rule, the dialog closes too: the field is behind it.
  done((await ed.schedule(at, () => onSchedule(at, done))) || blocked())
}

// ⌘S, ⌘⇧P, ⌘Z and ⌘⇧Z, and "Publish this page" in ⌘K (US-R104, US-R105,
// US-R122, US-R130): the shell owns the keys. The page's title names it under an
// overlay (US-R101).
useEditorCommands().register({
  save: () => { if (canEdit.value) void ed.save() },
  publish: () => void publish(),
  ...history.keys,
}, canPublish)
// 🔴 A REFUSED SAVE KEEPS WHAT WAS TYPED (US-R057): the form stays as it is
// and says why; the projects overview is one click away.
const refusal = computed(() => saveRefusal(t, ed.refused.value ?? undefined))
watch(() => ed.refused.value, (status) => { if (status) track('editor.save_refused', { status }) })
const shell = useShell()
watch(() => doc.value?.title, (title) => (shell.pageTitle.value = title || ''), { immediate: true })
onBeforeUnmount(() => (shell.pageTitle.value = ''))

// --- Visual mode ---
// The live preview is the default; ?view=form opts out.
const visual = computed(() => route.query.view !== 'form')
function setView(v: 'form' | 'visual') {
  router.replace({ query: { ...route.query, view: v === 'visual' ? undefined : 'form' } })
}

const { data: previewSettings } = await useAsyncData('preview-settings', () =>
  getPreviewSettings().catch(() => null),
)

// Live envelope: rebuilt from the unsaved body, debounced. `seq` drops a slow
// response that arrives after a newer one, so the preview never goes back in time.
const envelope = ref<Record<string, unknown> | null>(null)
const envelopeError = ref('')
let seq = 0
const loadEnvelope = debounce(async () => {
  const mine = ++seq
  try {
    const env = await previewEnvelope({
      type: doc.value!.type,
      slug: ed.current.value.slug,
      title: ed.current.value.title,
      locale: locale.value,
      body: body.value,
    })
    if (mine === seq) {
      envelope.value = env
      envelopeError.value = ''
    }
  } catch (e) {
    if (mine === seq) envelopeError.value = t('The preview could not be updated: {message}', { message: errorText(t, e) })
  }
}, 250)
function scheduleEnvelope() {
  if (visual.value && doc.value) loadEnvelope()
}
watch([() => ed.current.value, visual, locale], scheduleEnvelope, { deep: true, immediate: true })
onBeforeUnmount(() => loadEnvelope.cancel())

// --- Selection ---
// One for the page, Layers and the panel (useComponentEditor). Selecting
// anything brings the panel up on Edit.
const rail = ref('edit')
watch(() => components.selection.value, () => (rail.value = 'edit'))
// A refused slug is said under the slug.
watch(ed.slugError, (why) => { if (why) rail.value = 'info' })
const selectedInPreview = computed(() =>
  components.selectedPath.value ? bodyToEnvelopePath(components.selectedPath.value, blocksField.value) : null,
)
/** What a component is called in a comment; nothing for one that is gone. */
const componentName = (key: string) => components.places.value.find((p) => p.key === key)?.component._type
const fullscreen = ref(false)

/** Selects what is on a path and gives its field the cursor. */
const work = useTemplateRef<HTMLElement>('work')
async function select(at: string) {
  const { path } = fieldAt(at, problemContext.value)
  if (!path) return
  fullscreen.value = false
  // The component first, then the field: that opens the field's tab also when
  // the field was selected already and another tab was opened since.
  components.selectPath(path)
  components.select(components.selectedKey.value)
  await nextTick()
  components.selectPath(path)
  await focusField(() => work.value, components.selectedPath.value ?? path)
}

/** Opens what a broken rule is about, in the language it is about. */
function openProblem(p: Problem) {
  const { field, language } = fieldAt(p.path!, problemContext.value)
  if (field?.i18n) locale.value = language ?? mainLanguage.value
  void select(p.path!)
}

// Preview click → the innermost field under it (a click on a component's inner
// element without its own field lands on the component).
function onPreviewSelect(envPath: string, key?: string) {
  const path = envelopeToBodyPath(envPath, blocksField.value)
  // The site may be a moment behind, and its path about another component by
  // now; the key is not.
  const ref = path ? components.fieldRef(path) : undefined
  if (key && (!ref || !('key' in ref) || ref.key !== key)) components.select(key)
  else if (path) void select(path)
}

// Text typed on the page (US-R114): the field in the panel follows it.
function onPreviewText(envPath: string, value: string) {
  const path = envelopeToBodyPath(envPath, blocksField.value)
  if (path) components.setTextAt(path, value)
}
</script>

<template>
  <div v-if="doc" class="ed">
    <SideRail v-show="!fullscreen">
      <template #pages>
        <EditorPageTree
          ref="tree"
          :current-id="doc.id"
          :can-edit="canEdit"
          :types="(sch?.docTypes || []).filter((d) => !d.singleton).map((d) => d.type)"
          @open="(it: TreeItem) => navigateTo(`/${it.type}/${it.id}`)"
        />
      </template>
      <template #layers><LayersPanel :editor="components" :type="doc.type" :title="title" /></template>
    </SideRail>
    <div class="ed__main">
      <header class="ve-head">
        <nav class="ve-crumb" :aria-label="t('Breadcrumb')">
          <NuxtLink :to="`/${doc.type}`">{{ typeLabel(doc.type) }}</NuxtLink>
          <span aria-hidden="true"> / </span>
          <h1 class="ve-crumb__here">{{ title }}</h1>
        </nav>
        <EditorStatusLamp :status="doc.status" :schedule="doc.schedule" size="md" />
        <span class="ve-msg" role="status">{{ ed.dirty.value ? t('Unsaved changes') : '' }}</span>
        <LanguageSelect />
        <fieldset class="ve-toggle" :aria-label="t('View')">
          <button type="button" :class="{ on: !visual }" :aria-pressed="!visual" @click="setView('form')">{{ t('Form') }}</button>
          <button type="button" :class="{ on: visual }" :aria-pressed="visual" @click="setView('visual')">{{ t('Visual') }}</button>
        </fieldset>
        <template v-if="canEdit">
          <GTButton variant="outlined" size="sm" :disabled="!ed.canUndo.value" @click="history.undo()">{{ t('Undo') }}</GTButton>
          <GTButton variant="outlined" size="sm" :disabled="!ed.canRedo.value" @click="history.redo()">{{ t('Redo') }}</GTButton>
          <GTButton variant="outlined" size="sm" @click="duplicate">{{ t('Duplicate') }}</GTButton>
        </template>
        <GTButton v-if="canDelete" variant="negative" size="sm" :loading="deleting" :title="t('Move to Bin')" @click="askDelete = true">{{ t('Delete') }}</GTButton>
        <GTButton
          v-if="canEdit"
          variant="secondary"
          :disabled="!ed.dirty.value || !!ed.busy.value"
          :loading="ed.busy.value === 'save'"
          @click="ed.save()"
        >
          {{ t('Save') }}
        </GTButton>
        <EditorPublishMenu
          :doc="doc"
          :dirty="ed.dirty.value"
          :busy="ed.busy.value"
          :can-publish="canPublish"
          :can-edit="canEdit"
          @publish="publish()"
          @schedule="onSchedule"
          @cancel-schedule="ed.cancelSchedule()"
          @unpublish="ed.unpublish()"
          @discard="ed.discard()"
        />
      </header>
      <GTAlert v-if="refusal" variant="warning">
        {{ refusal }}
        <OrganisationContacts v-if="ed.refused.value === 403 && ws.org.value" :org-id="ws.org.value.id" />
        <GTButton variant="link" size="sm" @click="navigateTo('/')">{{ t('Choose a project') }}</GTButton>
      </GTAlert>
      <GTAlert v-if="ed.notice.value" :variant="ed.notice.value.kind" dismissible :close-label="t('Close')" @close="ed.notice.value = null">
        {{ ed.notice.value.text }}
        <GTButton v-if="ed.notice.value.retry" variant="link" size="sm" @click="ed.notice.value.retry()">{{ t('Try again') }}</GTButton>
      </GTAlert>
      <!-- The rules the saved draft breaks block publishing only (US-R244). -->
      <GTAlert v-if="ed.problems.value.length" variant="warning" :heading="t('Fix this before publishing')">
        <ul class="ed__missing">
          <li v-for="(p, i) in ed.problems.value" :key="i">
            <GTButton v-if="p.path" variant="link" size="sm" @click="openProblem(p)">{{ textOf(p) }}</GTButton>
            <span v-else>{{ textOf(p) }}</span>
          </li>
        </ul>
      </GTAlert>
      <GTAlert v-if="deleteError" variant="error">{{ deleteError }}</GTAlert>
      <p v-if="visual && envelopeError" class="rz-field__hint" style="color: var(--rz-danger); margin: 0 0 8px">
        {{ envelopeError }}
      </p>

      <div ref="work" class="ed__work">
        <VisualPreview
          v-if="visual"
          :locale="locale"
          v-model:fullscreen="fullscreen"
          class="ed__stage"
          :settings="previewSettings ?? { previewUrl: '', previewOrigin: '', previewReady: false }"
          :type="doc.type"
          :slug="ed.current.value.slug"
          :envelope="envelope"
          :selected="selectedInPreview"
          :doc-fields="docType?.fields || []"
          :block-defs="sch?.blocks || []"
          :selected-key="components.selectedKey.value"
          :can-edit="canEdit"
          @select="onPreviewSelect"
          @select-key="components.select"
          @text="onPreviewText"
        />
        <EditorRail
          v-show="!fullscreen || !visual"
          v-model:tab="rail"
          :class="{ 'ed__rail--wide': !visual }"
          :doc="doc"
          :title="ed.current.value.title"
          :slug="ed.current.value.slug"
          :component-key="components.selectedKey.value"
          :locale="locale"
          :can-edit="canEdit"
          :slug-locked="!!docType?.singleton"
          :slug-error="ed.slugError.value"
          :component-name="componentName"
          :members="members"
          :can-resolve="canResolve"
          @update:title="(v: string) => ed.setMeta('title', v)"
          @update:slug="(v: string) => ed.setMeta('slug', v)"
          @restore="(v: number) => ed.restore(v)"
        >
          <template #edit>
            <ComponentPanel v-if="docType" :editor="components" :fields="docType.fields" :title="title" />
            <p v-else class="rz-field__hint">{{ t('Unknown document type "{type}": not in the schema.', { type: doc.type }) }}</p>
          </template>
        </EditorRail>
      </div>
    </div>

    <EditorConflictDialog :conflict="ed.conflict.value" :members="members" @resolve="(k: 'mine' | 'theirs') => ed.resolveConflict(k)" />
    <GTConfirmDialog
      :open="askDelete"
      :title="deleteTitle"
      :message="t('It disappears from the list and from your sites right away. You can restore it from the Bin filter in Content.')"
      :confirm-label="t('Move to Bin')"
      :cancel-label="t('Cancel')"
      destructive
      :loading="deleting"
      @update:open="(v: boolean) => (askDelete = v)"
      @confirm="remove"
    />
  </div>
  <p v-else class="rz-field__hint">{{ t('Loading…') }}</p>
</template>

<style scoped>
/* As high as the window under the menu bar (36px) and the page's top padding
   (32px), with 16px below, so that only its parts scroll and the header stays. */
.ed { display: flex; gap: 16px; height: calc(100vh - 84px); min-height: 480px; margin-bottom: -40px; }
.ed__main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
.ed__work { flex: 1; min-height: 0; margin-top: 8px; display: flex; gap: 16px; }
.ed__stage { flex: 1; min-width: 0; }
.ed__rail--wide { flex: 0 1 720px; border-left: 0; padding-left: 0; }
.ed__missing { margin: 8px 0 0; padding-left: 16px; }
.ve-head {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  margin: -24px 0 8px;
  min-height: 56px;
}
.ve-crumb {
  flex: 1;
  min-width: 0;
  color: var(--rz-text-muted);
  font-size: 15px;
}
.ve-crumb a {
  color: var(--rz-text-muted);
}
.ve-crumb a:hover {
  color: var(--rz-primary-dark);
}
.ve-crumb__here {
  display: inline;
  margin: 0;
  font: inherit;
  color: var(--rz-text);
}
.ve-msg {
  color: var(--rz-text-muted);
  font-size: 14px;
}
.ve-toggle {
  display: flex;
  margin: 0;
  padding: 0;
  min-width: 0;
  border: 1px solid var(--rz-border);
  border-radius: 8px;
  overflow: hidden;
}
.ve-toggle button {
  font-size: 13px;
  padding: 6px 12px;
  border: 0;
  background: var(--rz-bg);
  color: var(--rz-text-muted);
  cursor: pointer;
}
.ve-toggle button.on {
  background: var(--rz-bg-subtle);
  color: var(--rz-text);
  font-weight: 600;
}
@media (max-width: 1100px) {
  .ed {
    height: auto;
    margin-bottom: 0;
  }
  .ed__work {
    flex-direction: column;
  }
  .ed__stage {
    height: 90vh;
    flex: none;
  }
}
</style>
