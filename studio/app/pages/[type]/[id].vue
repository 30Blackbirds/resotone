<script setup lang="ts">
// The editor (M6): the document's bar over Pages and Layers | the page itself |
// Edit, Info, Comments, History, JSON. Every edit is a draft (PUT /draft): nothing goes live until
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
import UndoButtons from '~/components/editor/UndoButtons.vue'
import { GTAlert, GTButton, GTIconButton } from '@grundtone/vue'
import { useComponentEditor } from '~/composables/useComponentEditor'
import { useBodyProblems } from '~/composables/useBodyProblems'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { useTimeZone } from '~/composables/useTimeZone'
import { useEditorHistory } from '~/composables/useEditorHistory'
import { useCommentRights, useOpenPage, usePageRights, usePagesChanged, type PageRef } from '~/composables/usePageActions'
import { bodyToEnvelopePath, envelopeToBodyPath } from '~/utils/visualEditing'
import { errorText } from '~/utils/errorText'
import { saveRefusal } from '~/utils/shell'
import { documentTitle } from '~/utils/fieldLayout'
import { fieldsOf, withKeys } from '~/utils/editor/componentTree'
import type { Change } from '~/utils/editor/compare'
import { shownReview } from '~/utils/editor/review'
import { usePreviewAddresses } from '~/composables/usePreviewAddresses'
import { useSiteNote } from '~/composables/useSiteNote'
import { joinSlug, splitSlug } from '~/utils/editor/folders'
import { focusField } from '~/utils/editor/focusField'
import type { Member, TreeItem } from '~/utils/editor/types'
import { fieldAt, MARK_EMPTY, problemText, type Problem } from '~/utils/components'

// The frame goes from edge to edge under the menu bar.
definePageMeta({ fill: true })

const { t } = useT()
const route = useRoute()
const router = useRouter()
const id = computed(() => route.params.id as string)
const { schema, homePage, previewEnvelope, editor, documentProblems } = useResonans()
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
// Beside "Published" when a build of the site follows.
const siteNote = ref('')
const noteOfSite = useSiteNote()
watch(ed.notice, async (n) => {
  siteNote.value = ''
  if (n?.did !== 'published' || !doc.value) return
  const note = await noteOfSite(doc.value.type)
  if (ed.notice.value === n) siteNote.value = note
})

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

// The page the project opens on is the front page of the site (US-R041).
const [{ data: preview }, { data: home }] = await Promise.all([usePreviewAddresses(), useAsyncData(`home-page-${ws.project.value?.id ?? ''}`, () => homePage().catch(() => null))])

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

// Activity leads to the page as it was after a change: History is open there.
const showVersion = ref<{ at: string }>()
watch(() => (doc.value?.id === id.value ? route.query.history : undefined), async (at) => {
  if (typeof at !== 'string') return
  const { history: _h, ...query } = route.query
  fullscreen.value = false
  rail.value = 'history'
  showVersion.value = { at }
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

// Text typed on the page (US-R371): the field in the panel follows it. An
// envelope that is on its way is from before it and would take it off the page
// again, so it is dropped. A text that was refused is taken off by the new one.
function onPreviewText(envPath: string, value: string) {
  const path = envelopeToBodyPath(envPath, blocksField.value)
  if (path) components.setTextAt(path, value)
  seq++
  scheduleEnvelope()
}
</script>

<template>
  <div v-if="doc" class="ed">
    <header class="ed__bar">
      <div class="ed__page">
        <h1>{{ title }}</h1>
        <span class="ed__address">/{{ slug }}</span>
      </div>
      <PageMenu :page="pageRef" :single="!!docType?.singleton" />
      <EditorStatusLamp :status="doc.status" :schedule="doc.schedule" size="md" />
      <ReviewTag v-if="shownReview(doc)" :state="shownReview(doc)!" />
      <template v-if="canEdit">
        <span class="ed__line" aria-hidden="true" />
        <UndoButtons :can-undo="ed.canUndo.value" :can-redo="ed.canRedo.value" @undo="history.undo()" @redo="history.redo()" />
      </template>
      <span class="ed__unsaved" role="status">{{ ed.dirty.value ? t('Unsaved changes') : '' }}</span>
      <span class="ed__space" />
      <fieldset class="ed__views" :aria-label="t('View')">
        <button v-for="v in views" :key="v.id" type="button" class="rz-quiet" :aria-pressed="view === v.id" @click="setView(v.id)">{{ v.label }}</button>
      </fieldset>
      <LanguageSelect />
      <GTButton v-if="canEdit" variant="outlined" size="sm" raised :disabled="!ed.dirty.value || !!ed.busy.value" :loading="ed.busy.value === 'save'" @click="ed.save()">{{ t('Save') }}</GTButton>
      <!-- An answer is for what is saved, so not over changes that are not. -->
      <template v-if="answers">
        <GTButton size="sm" variant="outlined" :disabled="ed.dirty.value || !!ed.busy.value" @click="sendingBack = true">{{ t('Send back') }}</GTButton>
        <GTButton size="sm" :variant="canPublish ? 'outlined' : 'primary'" :disabled="ed.dirty.value || !!ed.busy.value" :loading="ed.busy.value === 'review' && !sendingBack && !asking" @click="answer()">{{ t('Approve') }}</GTButton>
      </template>
      <GTButton v-if="asksHere" size="sm" :variant="doc.review?.state === 'in_review' ? 'outlined' : 'primary'" :disabled="!differs || !!ed.busy.value" @click="asking = true">{{ t('Send for review') }}</GTButton>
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
    <div ref="work" class="ed__body">
      <SideRail v-show="!fullscreen" class="ed__left">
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
      <div class="ed__notes">
        <GTAlert v-if="refusal" variant="warning">
          {{ refusal }}
          <OrganisationContacts v-if="ed.refused.value === 403 && ws.org.value" :org-id="ws.org.value.id" />
          <GTButton variant="link" size="sm" @click="navigateTo('/')">{{ t('Choose a project') }}</GTButton>
        </GTAlert>
        <GTAlert v-if="ed.notice.value" :variant="ed.notice.value.kind" dismissible :close-label="t('Close')" @close="ed.notice.value = null">
          {{ ed.notice.value.text }}<template v-if="siteNote">. {{ siteNote }}</template>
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
        <p v-if="visual && envelopeError" class="ed__error">
          {{ envelopeError }}
        </p>
      </div>

      <VisualPreview
        v-if="visual"
        :locale="locale"
        v-model:fullscreen="fullscreen"
        class="ed__stage"
        :preview="preview ?? null"
        :home="home?.document?.id === doc.id"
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
        class="ed__right"
        :class="{ 'ed__right--wide': view === 'form' }"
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
        :show-version="showVersion"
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

    <SendForReviewDialog v-model:open="asking" :title="title" :busy="!!ed.busy.value" :send="sendForReview" />
    <SendBackDialog v-model:open="sendingBack" :to="doc.review?.sentByName || t('Someone')" :busy="!!ed.busy.value" :send="answer" />
    <EditorConflictDialog :conflict="ed.conflict.value" :members="members" @resolve="(k: 'mine' | 'theirs') => ed.resolveConflict(k)" />
  </div>
  <p v-else class="ed__loading">{{ t('Loading…') }}</p>
</template>

<style scoped>
/* As high as the window under the menu bar, so that only its parts scroll. The
   desk shows behind the site. */
.ed { display: flex; flex-direction: column; height: 100%; min-height: 480px; }
.ed__bar {
  flex: none;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 8px;
  min-height: 44px;
  box-sizing: border-box;
  padding: 4px 12px;
  border-bottom: 1px solid var(--rz-ink);
  background: var(--rz-surface);
}
.ed__page { min-width: 0; max-width: 320px; }
.ed__page h1,
.ed__address { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ed__page h1 { margin: 0; font: 600 14px/16px var(--rz-font); letter-spacing: normal; }
.ed__address { display: block; font: 11px/14px var(--rz-font-mono); color: var(--rz-text-muted); }
/* What does not fit is on a line of its own, still at the right. */
.ed__bar > :last-child { margin-left: auto; }
.ed__line { width: 1px; height: 20px; background: var(--rz-border-strong); }
.ed__unsaved { font-size: 13px; color: var(--rz-text-muted); }
.ed__space { flex: 1; }
.ed__views { display: flex; gap: 4px; margin: 0; padding: 0; min-width: 0; border: 0; }
.ed__views button { padding: 0 8px; font-size: 13px; }
.ed__body {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template: auto minmax(0, 1fr) / auto minmax(0, 1fr) auto;
}
.ed__left { grid-area: 1 / 1 / 3; }
.ed__right { grid-area: 1 / 3 / 3; }
.ed__right--wide { grid-area: 2 / 2 / 3 / 4; width: auto; border-left: 0; }
.ed__right--wide :deep(.gt-tabs__panels > *) { max-width: 720px; }
.ed__stage { grid-area: 2 / 2; min-width: 0; min-height: 0; }
/* A long list of problems scrolls here: the page under it stays in view. */
.ed__notes { grid-area: 1 / 2; display: grid; gap: 8px; max-height: 40vh; padding: 16px 24px 0; overflow-y: auto; }
.ed__notes:not(:has(> *)) { display: none; }
.ed__missing { margin: 8px 0 0; padding-left: 16px; }
.ed__error { margin: 0; padding: 8px 12px; border-radius: 6px; background: var(--rz-surface); font-size: 13px; color: var(--rz-danger); }
.ed__loading { margin: 0; padding: 16px; color: var(--rz-text-muted); }
@media (max-width: 1400px) {
  .ed__page { max-width: 200px; }
}
/* Too narrow for three side by side: the panel is under the page. */
@media (max-width: 1100px) {
  .ed { height: auto; min-height: 100%; }
  .ed__body { grid-template: auto 90vh auto / auto minmax(0, 1fr); }
  .ed__left { grid-area: 1 / 1 / 4; }
  .ed__right { grid-area: 3 / 2; width: auto; border-left: 0; border-top: 1px solid var(--rz-ink); }
  .ed__right--wide { grid-area: 2 / 2 / 4; border-top: 0; }
}
@media (max-width: 640px) {
  .ed__body { grid-template: auto auto 90vh auto / minmax(0, 1fr); }
  .ed__left { grid-area: 1 / 1; }
  .ed__notes { grid-area: 2 / 1; padding-inline: 12px; }
  .ed__stage { grid-area: 3 / 1; padding-inline: 12px; }
  .ed__right { grid-area: 4 / 1; }
  .ed__right--wide { grid-area: 3 / 1 / 5; }
}
</style>
