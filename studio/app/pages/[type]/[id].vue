<script setup lang="ts">
// The editor (M6): Pages and Layers | the page itself | Edit, Info, Comments,
// History, JSON. Every edit is a draft (PUT /draft): nothing goes live until
// Publish (US-R130). Same editor for every content type.
//
// Visual mode shows the site in draft mode in the middle, updated live from the
// unsaved body. Selection works both ways: click an element on the page → its
// component and field are selected in Layers and the panel, and the other way
// round. Without it (?view=form) the panel has the room. ?view=changes shows
// what differs from the published page, or from ?version= (US-R168).
import { debounce } from '@grundtone/utils'
import ChangesView from '~/components/editor/ChangesView.vue'
import ComponentPanel from '~/components/editor/ComponentPanel.vue'
import LayersPanel from '~/components/editor/LayersPanel.vue'
import LanguageSelect from '~/components/editor/LanguageSelect.vue'
import PageMenu from '~/components/editor/PageMenu.vue'
import ReviewNote from '~/components/editor/ReviewNote.vue'
import ReviewTag from '~/components/editor/ReviewTag.vue'
import SendBackDialog from '~/components/editor/SendBackDialog.vue'
import SendForReviewDialog from '~/components/editor/SendForReviewDialog.vue'
import SideRail from '~/components/editor/SideRail.vue'
import { GTAlert, GTButton } from '@grundtone/vue'
import { useComponentEditor } from '~/composables/useComponentEditor'
import { useBodyProblems } from '~/composables/useBodyProblems'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { useTimeZone } from '~/composables/useTimeZone'
import { useEditorHistory } from '~/composables/useEditorHistory'
import { useCommentRights, useOpenPage, usePageRights, usePagesChanged, type PageRef } from '~/composables/usePageActions'
import { bodyToEnvelopePath, envelopeToBodyPath } from '~/utils/visualEditing'
import { errorText } from '~/utils/errorText'
import { saveRefusal } from '~/utils/shell'
import { tabLabel } from '~/utils/names'
import { documentTitle } from '~/utils/fieldLayout'
import { fieldsOf, withKeys } from '~/utils/editor/componentTree'
import type { Change } from '~/utils/editor/compare'
import { shownReview } from '~/utils/editor/review'
import { joinSlug, splitSlug } from '~/utils/editor/folders'
import { focusField } from '~/utils/editor/focusField'
import type { Member, TreeItem } from '~/utils/editor/types'
import { fieldAt, MARK_EMPTY, problemText, type Problem } from '~/utils/components'

const { t } = useT()
const route = useRoute()
const router = useRouter()
const id = computed(() => route.params.id as string)
const { schema, getPreviewSettings, previewEnvelope, editor, documentProblems } = useResonans()
const ws = useWorkspace()

const { data: sch } = await useAsyncData('schema-edit', () => schema())
const members = ref<Member[]>([])
onMounted(async () => { members.value = await editor.members().catch(() => []) })

const { canEdit, canPublish, canReview } = usePageRights()
const commentRights = useCommentRights()

const fieldsOfType = (type?: string) => sch.value?.docTypes.find((d) => d.type === type)?.fields ?? []
const ed = useDraftEditor(t, editor, () => id.value, (b, d) => withKeys(b, { fields: fieldsOfType(d.type), components: sch.value?.blocks ?? [] }))
await useAsyncData(() => `draft-${id.value}`, () => ed.load().then(() => true), { watch: [id] })
const doc = computed(() => ed.doc.value)

const docType = computed(() => sch.value?.docTypes.find((d) => d.type === doc.value?.type))
const blocksField = computed(() => docType.value?.fields.find((f) => f.type === 'blocks')?.name)
const body = computed(() => ed.current.value.body)
// The one language of the panel, the preview and the JSON (US-R120).
const { language: locale, main: mainLanguage, languages, load: loadLanguages } = useContentLanguages()
const { load: loadZone } = useTimeZone()
onMounted(() => Promise.all([loadLanguages(), loadZone()]))
/** What the page is called on screen: its title field when it has one, as in the
 *  page tree (US-R240). */
const title = computed(() => documentTitle(ed.current.value, docType.value?.fields, mainLanguage.value) || t('Untitled'))
const model = computed(() => ({ fields: fieldsOfType(doc.value?.type), components: sch.value?.blocks ?? [] }))
const components = useComponentEditor(ed, {
  model: () => model.value,
  canEdit: () => canEdit.value,
  locale: () => locale.value,
})

const history = useEditorHistory(ed, components)
useBodyProblems({ type: () => docType.value?.type ?? '', body: () => body.value, canEdit: () => canEdit.value })

// Leaving with unsaved changes warns first (US-R130).
const leave = useLeaveGuard(ed.dirty)

function openPage(it: TreeItem) {
  if (it.id === id.value) return
  track('editor.page_opened', { type: it.type })
  void navigateTo(`/${it.type}/${it.id}`)
}

// The tree shows what is saved, so it reads again when that changed.
const changed = usePagesChanged()
const savedTitle = computed(() => doc.value && documentTitle(doc.value, docType.value?.fields, mainLanguage.value))
watch(() => [doc.value?.status, savedTitle.value, doc.value?.schedule?.publishAt, doc.value && shownReview(doc.value)], () => changed.value++)

// The page's menu acts on this page too (US-R125, US-R126).
useOpenPage({
  id: () => id.value,
  version: () => doc.value?.version,
  folder: () => doc.value?.folderId,
  dirty: () => ed.dirty.value,
  save: () => ed.save(),
  renamed: ed.renamed,
  release: leave.release,
})
const pageRef = computed<PageRef>(() => ({ id: doc.value!.id, type: doc.value!.type, title: title.value, slug: doc.value!.slug, folderId: doc.value!.folderId, status: doc.value!.status }))
/** The address as it is on screen: the folder's part, and the last one typed. */
const slug = computed(() => joinSlug(splitSlug(doc.value?.slug ?? '').folder, ed.current.value.slug))
async function setTags(tags: string[]) {
  if (await ed.setTags(tags)) track('document.tags_changed', { count: tags.length })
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

// The empty required fields say so where they are (US-R132).
provide(MARK_EMPTY, computed(() => ed.problems.value.some((p) => p.rule === 'required')))

/** Whether broken rules stopped the last action; then the first is selected. */
function blocked(): boolean {
  const first = ed.notice.value?.kind === 'error' ? ed.problems.value[0] : undefined
  if (first?.path) void openProblem(first)
  return !!first
}

async function publish() {
  // The problems are listed already: one that is chosen while this waits for
  // its answer keeps the cursor.
  const before = components.selection.value
  await ed.publish(publish)
  if (components.selection.value === before) blocked()
}

async function onSchedule(at: Date, done: (ok: boolean) => void) {
  // Blocked by a rule, the dialog closes too: the field is behind it.
  done((await ed.schedule(at, () => onSchedule(at, done))) || blocked())
}

// --- Review (US-R164, US-R165) ---
const asking = ref(false)
const sendingBack = ref(false)
const differs = computed(() => ed.dirty.value || doc.value?.status !== 'published')
// A Publisher need not ask, unless the project says so; then it is in the menu.
const asksHere = computed(() => canEdit.value && (!canPublish.value || !!doc.value?.approvalMissing))
const answers = computed(() => canReview.value && doc.value?.review?.state === 'in_review')
async function sendForReview(input: { asked?: string; message: string }) {
  const sent = await ed.sendForReview(input)
  if (sent) track('review.sent', { asked: input.asked ? 'one' : 'anyone' })
  return sent
}
async function answer(message?: string) {
  const done = await ed.answerReview(message)
  if (done) track('review.answered', { answer: message === undefined ? 'approved' : 'sent_back' })
  return done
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

// --- Form, Visual and Changes ---
type View = 'form' | 'visual' | 'changes'
// The live preview is the default.
const view = computed<View>(() => (route.query.view === 'form' || route.query.view === 'changes' ? route.query.view : 'visual'))
const visual = computed(() => view.value === 'visual')
const views = computed<{ id: View; label: string }[]>(() => [{ id: 'form', label: t('Form') }, { id: 'visual', label: t('Visual') }, { id: 'changes', label: t('Changes') }])
/** The version the page is compared with; none is the published page. */
const compared = computed(() => (view.value === 'changes' && Number(route.query.version)) || undefined)
async function setView(v: View, version?: number) {
  if (v === 'changes') {
    fullscreen.value = false
    if (view.value !== v || compared.value !== version) track('editor.compared', { with: version ? 'version' : 'published' })
  }
  await router.replace({ query: { ...route.query, view: v === 'visual' ? undefined : v, version: version ? String(version) : undefined } })
}
const onScreen = computed(() => ({ title: ed.current.value.title, slug: slug.value, body: body.value }))

/** Shows a changed component on the page, its first changed field in the
 *  panel, in a language it changed in (US-R168). */
async function showChange({ key, rows }: Change) {
  await setView('visual')
  const spoken = rows.flatMap((r) => r.language ?? [])
  if (spoken.length && !spoken.includes(locale.value)) {
    const other = spoken.find((l) => languages.value.includes(l))
    if (other) locale.value = other
  }
  const at = components.places.value.find((p) => p.key === key)
  if (!at) return
  const field = rows.map((r) => r.field.name).find((name) => fieldsOf(at.component._type, model.value.components).some((f) => f.name === name))
  if (field) await select(`${at.path}.${field}`)
  else components.select(key)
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
      slug: slug.value,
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
watch([() => ed.current.value, slug, visual, locale], scheduleEnvelope, { deep: true, immediate: true })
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

// Opened for a comment, from Activity (US-R128, US-R344): what it is about is
// selected, Comments is open, and the address is the page's own again.
const showComment = ref<{ id: string }>()
watch(() => (doc.value?.id === id.value ? route.query.comment : undefined), async (comment) => {
  if (typeof comment !== 'string') return
  const { comment: _c, on, ...query } = route.query
  components.select(typeof on === 'string' && componentName(on) ? on : '')
  fullscreen.value = false
  await nextTick() // selecting opens Edit
  rail.value = 'comments'
  showComment.value = { id: comment }
  await router.replace({ query })
}, { immediate: true })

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
          :current-id="doc.id"
          :can-edit="canEdit"
          :types="(sch?.docTypes || []).filter((d) => !d.singleton).map((d) => d.type)"
          @open="openPage"
        />
      </template>
      <template #layers><LayersPanel :editor="components" :type="doc.type" :title="title" /></template>
    </SideRail>
    <div class="ed__main">
      <header class="ve-head">
        <div class="ve-page">
          <nav class="ve-crumb" :aria-label="t('Breadcrumb')">
            <NuxtLink :to="`/${doc.type}`">{{ tabLabel(doc.type) }}</NuxtLink>
            <span aria-hidden="true"> / </span>
            <h1 class="ve-crumb__here">{{ title }}</h1>
          </nav>
          <PageMenu :page="pageRef" :single="!!docType?.singleton" />
        </div>
        <EditorStatusLamp :status="doc.status" :schedule="doc.schedule" size="md" />
        <ReviewTag v-if="shownReview(doc)" :state="shownReview(doc)!" />
        <span class="ve-msg" role="status">{{ ed.dirty.value ? t('Unsaved changes') : '' }}</span>
        <LanguageSelect />
        <fieldset class="ve-toggle" :aria-label="t('View')">
          <button v-for="v in views" :key="v.id" type="button" :class="{ on: view === v.id }" :aria-pressed="view === v.id" @click="setView(v.id)">{{ v.label }}</button>
        </fieldset>
        <template v-if="canEdit">
          <GTButton variant="outlined" size="sm" :disabled="!ed.canUndo.value" @click="history.undo()">{{ t('Undo') }}</GTButton>
          <GTButton variant="outlined" size="sm" :disabled="!ed.canRedo.value" @click="history.redo()">{{ t('Redo') }}</GTButton>
        </template>
        <GTButton
          v-if="canEdit"
          variant="secondary"
          :disabled="!ed.dirty.value || !!ed.busy.value"
          :loading="ed.busy.value === 'save'"
          @click="ed.save()"
        >
          {{ t('Save') }}
        </GTButton>
        <!-- An answer is for what is saved, so not over changes that are not. -->
        <template v-if="answers">
          <GTButton variant="outlined" :disabled="ed.dirty.value || !!ed.busy.value" @click="sendingBack = true">{{ t('Send back') }}</GTButton>
          <GTButton :variant="canPublish ? 'outlined' : 'primary'" :disabled="ed.dirty.value || !!ed.busy.value" :loading="ed.busy.value === 'review' && !sendingBack && !asking" @click="answer()">{{ t('Approve') }}</GTButton>
        </template>
        <GTButton v-if="asksHere" :variant="doc.review?.state === 'in_review' ? 'outlined' : 'primary'" :disabled="!differs || !!ed.busy.value" @click="asking = true">{{ t('Send for review') }}</GTButton>
        <EditorPublishMenu
          :doc="doc"
          :title="title"
          :dirty="ed.dirty.value"
          :busy="ed.busy.value"
          :can-publish="canPublish"
          :can-edit="canEdit"
          @publish="publish()"
          @schedule="onSchedule"
          @cancel-schedule="ed.cancelSchedule()"
          @unpublish="ed.unpublish()"
          @discard="ed.discard()"
          @review="asking = true"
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
      <ReviewNote :doc="doc" :can-edit="canEdit" :can-publish="canPublish" :members="members" :comparing="view === 'changes'" @send="asking = true" @compare="setView('changes')" />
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
          :slug="slug"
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
        <ChangesView
          v-else-if="view === 'changes'"
          class="ed__stage"
          :version="compared"
          :doc="doc"
          :now="onScreen"
          :title="title"
          :model="model"
          :main="mainLanguage"
          :languages="languages"
          :locale="locale"
          @update:version="(v?: number) => setView('changes', v)"
          @show="showChange"
        />
        <EditorRail
          v-show="!fullscreen || !visual"
          v-model:tab="rail"
          :class="{ 'ed__rail--wide': view === 'form' }"
          :doc="doc"
          :title="ed.current.value.title"
          :slug="ed.current.value.slug"
          :component-key="components.selectedKey.value"
          :locale="locale"
          :can-edit="canEdit"
          :can-publish="canPublish"
          :reviewer="ws.role.value === 'reviewer'"
          :busy="!!ed.busy.value"
          :slug-locked="!!docType?.singleton"
          :slug-error="ed.slugError.value"
          :component-name="componentName"
          :members="members"
          :comment-rights="commentRights"
          :show-comment="showComment"
          @update:title="(v: string) => ed.setMeta('title', v)"
          @update:slug="(v: string) => ed.setMeta('slug', v)"
          @tags="setTags"
          :compared="compared"
          @restore="(v: number) => ed.restore(v)"
          @compare="(v: number) => setView('changes', v)"
        >
          <template #edit>
            <ComponentPanel v-if="docType" :editor="components" :fields="docType.fields" :title="title" />
            <p v-else class="rz-field__hint">{{ t('Unknown document type "{type}": not in the schema.', { type: doc.type }) }}</p>
          </template>
        </EditorRail>
      </div>
    </div>

    <SendForReviewDialog v-model:open="asking" :title="title" :busy="!!ed.busy.value" :send="sendForReview" />
    <SendBackDialog v-model:open="sendingBack" :to="doc.review?.sentByName || t('Someone')" :busy="!!ed.busy.value" :send="answer" />
    <EditorConflictDialog :conflict="ed.conflict.value" :members="members" @resolve="(k: 'mine' | 'theirs') => ed.resolveConflict(k)" />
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
.ve-page {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 4px;
}
.ve-crumb {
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
  background: var(--rz-selection-soft);
  color: var(--rz-primary-tint-text);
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
