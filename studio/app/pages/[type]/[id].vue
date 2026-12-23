<script setup lang="ts">
// The editor (M6): page tree | fields and live preview | Info, Comments,
// History, JSON. Every edit is a draft (PUT /draft): nothing goes live until
// Publish (US-R130). Same editor for every content type.
//
// Visual mode (prototype #4) splits the canvas: the form in an editor column,
// the tenant's frontend in draft mode next to it, updated live from the unsaved
// body. Selection works both ways: click an element in the preview → its
// block/field is selected in the editor, and the other way round.
import { debounce } from '@grundtone/utils'
import FieldForm from '~/components/editor/FieldForm.vue'
import { GTAlert, GTButton, GTConfirmDialog } from '@grundtone/vue'
import { bodyToEnvelopePath, envelopeToBodyPath, pathOfKey, setText } from '~/utils/visualEditing'
import { atLeast } from '~/utils/workspace'
import { saveRefusal } from '~/utils/shell'
import { openBlocksAround } from '~/utils/editor/openBlocks'
import type { Comment, Member, TreeItem } from '~/utils/editor/types'
import { fieldAt, MARK_EMPTY, problemText, type Problem } from '~/utils/components'
import { SELECTED_PATH } from '~/utils/fieldLayout'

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

const ed = useDraftEditor(editor, () => id.value)
await useAsyncData(() => `draft-${id.value}`, () => ed.load().then(() => true), { watch: [id] })
const doc = computed(() => ed.doc.value)

const docType = computed(() => sch.value?.docTypes.find((d) => d.type === doc.value?.type))
const typeLabel = (type: string) => {
  const words = type.replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase()
  return words.charAt(0).toUpperCase() + words.slice(1)
}
const blocksField = computed(() => docType.value?.fields.find((f) => f.type === 'blocks')?.name)
const body = computed(() => ed.current.value.body)

// One undo step per burst of typing in a field, not one per key.
let lastField = ''
let lastAt = 0
function setField(name: string, v: unknown) {
  const now = Date.now()
  if (name !== lastField || now - lastAt > 800) ed.beforeChange()
  lastField = name
  lastAt = now
  ed.current.value = { ...ed.current.value, body: { ...ed.current.value.body, [name]: v } }
}
function setMeta(key: 'title' | 'slug', v: string) {
  ed.beforeChange()
  ed.current.value = { ...ed.current.value, [key]: v }
}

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
    deleteError.value = t('Could not delete: {message}', { message: (e as { message?: string })?.message ?? t('unknown error') })
  } finally {
    deleting.value = false
    askDelete.value = false
  }
}

// The rules the saved draft breaks, read again after every save, so the list
// is there before anyone presses Publish (US-R209).
watch(
  () => ed.doc.value?.version,
  async (v) => {
    if (v === undefined || !doc.value) return
    ed.problems.value = await documentProblems(doc.value.id).catch(() => ed.problems.value)
  },
)

const problemContext = computed(() => ({ fields: docType.value?.fields ?? [], components: sch.value?.blocks, body: body.value }))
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
  if (first?.path) void select(first.path)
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
// US-R118, US-R130): the shell owns the keys, and inside a text field the
// browser's own undo of that field wins. The page's title names it under an
// overlay (US-R101).
useEditorCommands().register({
  save: () => { if (canEdit.value) void ed.save() },
  publish: () => { if (canPublish.value) void publish() },
  undo: () => ed.undo(),
  redo: () => ed.redo(),
})
// 🔴 A REFUSED SAVE KEEPS WHAT WAS TYPED (US-R057): the form stays as it is
// and says why; the projects overview is one click away.
const refusal = computed(() => saveRefusal(t, ed.refused.value ?? undefined))
watch(() => ed.refused.value, (status) => { if (status) track('editor.save_refused', { status }) })
const shell = useShell()
watch(() => doc.value?.title, (title) => (shell.pageTitle.value = title || ''), { immediate: true })
onBeforeUnmount(() => (shell.pageTitle.value = ''))

// --- Visual mode ---
// Block list + live preview is the default; ?view=form opts out.
const visual = computed(() => route.query.view !== 'form')
function setView(v: 'form' | 'visual') {
  router.replace({ query: { ...route.query, view: v === 'visual' ? undefined : 'form' } })
}

const { data: previewSettings } = await useAsyncData('preview-settings', () =>
  getPreviewSettings().catch(() => null),
)
const locale = ref('da')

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
    if (mine === seq) envelopeError.value = t('The preview could not be updated: {message}', { message: (e as Error).message })
  }
}, 250)
function scheduleEnvelope() {
  if (visual.value && doc.value) loadEnvelope()
}
watch([() => ed.current.value, visual, locale], scheduleEnvelope, { deep: true, immediate: true })
onBeforeUnmount(() => loadEnvelope.cancel())

// Selection, kept as a BODY path ("body.2.heading"). The editor marks the field
// and its block; the preview gets the envelope path.
const editorPane = ref<HTMLElement | null>(null)
const selected = ref<string | null>(null)
provide(SELECTED_PATH, selected)
// The selected component: the innermost one with a _key on the selected
// path, so a card in a grid is the card (US-R112). Comments are about it too.
const selectedKey = computed(() => {
  let node: unknown = body.value
  let key = ''
  for (const seg of selected.value?.split('.') ?? []) {
    if (!node || typeof node !== 'object') break
    node = (node as Record<string, unknown>)[seg]
    const k = (node as { _key?: unknown } | null)?._key
    if (typeof k === 'string') key = k
  }
  return key
})
const selectedInPreview = computed(() =>
  selected.value ? bodyToEnvelopePath(selected.value, blocksField.value) : null,
)

function fieldEl(path: string) {
  return editorPane.value?.querySelector<HTMLElement>(`[data-field-path="${CSS.escape(path)}"]`) ?? null
}

/** Selects a field or a block and shows it: the tabs and the closed blocks
 *  around it open, and the field takes the cursor. */
async function select(at: string) {
  const { path } = fieldAt(at, problemContext.value)
  if (!path) return
  // Selecting it opens its tabs. Again, too, when another tab was opened since.
  if (selected.value === path) {
    selected.value = null
    await nextTick()
  }
  selected.value = path
  await nextTick()
  // A tab takes the length of its transition to show its fields.
  for (let i = 0; i < 40 && !fieldEl(path); i++) await new Promise((done) => setTimeout(done, 25))
  if (selected.value !== path) return // something else was picked meanwhile
  // A field that is not shown (US-R241) leaves the nearest one around it.
  const segs = path.split('.')
  for (let n = segs.length; n > 0; n--) {
    const p = segs.slice(0, n).join('.')
    const el = fieldEl(p)
    if (!el) continue
    openBlocksAround(el)
    selected.value = p
    await nextTick() // a field in a closed block cannot take the cursor
    el.scrollIntoView({ block: 'center', behavior: 'smooth' })
    el.querySelector<HTMLElement>('input, textarea, [contenteditable="true"]')?.focus({ preventScroll: true })
    return
  }
}

// Preview click → the innermost field under it (a click on a block's inner
// element without its own field lands on the block).
function onPreviewSelect(envPath: string) {
  const path = envelopeToBodyPath(envPath, blocksField.value)
  if (path) void select(path)
}

// A v2 bridge selects a component by its _key; one Studio does not know is
// ignored (US-R112).
function onPreviewSelectKey(key: string) {
  const path = pathOfKey(body.value, key)
  if (path) void select(path)
}

// Text typed on the page (US-R114): the field in the panel follows it.
function onPreviewText(envPath: string, value: string) {
  const path = envelopeToBodyPath(envPath, blocksField.value)
  if (!path || !canEdit.value) return
  const next = setText(body.value, path, value, locale.value)
  if (!next) return
  const root = path.split('.')[0]!
  setField(root, next[root])
}

// Editor click or focus → innermost field (or block card) under it.
function onEditorPick(e: Event) {
  const el = (e.target as HTMLElement | null)?.closest<HTMLElement>('[data-field-path]')
  if (el?.dataset.fieldPath) selected.value = el.dataset.fieldPath
}

// Mark the selected field AND the block card that contains it (prototype:
// .pv__blk--on). Applied to the DOM because fields are rendered recursively.
watch(
  [selected, visual],
  () => {
    if (!editorPane.value) return
    editorPane.value.querySelectorAll('.ve-on, .ve-blk-on').forEach((n) => n.classList.remove('ve-on', 've-blk-on'))
    if (!visual.value || !selected.value) return
    fieldEl(selected.value)?.classList.add('ve-on')
    const segs = selected.value.split('.')
    if (blocksField.value && segs[0] === blocksField.value && segs.length >= 2) {
      fieldEl(segs.slice(0, 2).join('.'))?.classList.add('ve-blk-on')
    }
  },
  { flush: 'post' },
)
</script>

<template>
  <div v-if="doc" class="ed">
    <EditorPageTree
      ref="tree"
      class="ed__tree"
      :current-id="doc.id"
      :can-edit="canEdit"
      :types="(sch?.docTypes || []).filter((d) => !d.singleton).map((d) => d.type)"
      @open="(it: TreeItem) => navigateTo(`/${it.type}/${it.id}`)"
    />
    <div class="ed__main" :class="{ 've-layout': visual }">
      <header class="ve-head">
        <nav class="ve-crumb" :aria-label="t('Breadcrumb')">
          <NuxtLink :to="`/${doc.type}`">{{ typeLabel(doc.type) }}</NuxtLink>
          <span aria-hidden="true"> / </span>
          <h1 class="ve-crumb__here">{{ ed.current.value.title || t('Untitled') }}</h1>
        </nav>
        <EditorStatusLamp :status="doc.status" :schedule="doc.schedule" size="md" />
        <span class="ve-msg" role="status">{{ ed.dirty.value ? t('Unsaved changes') : '' }}</span>
        <fieldset class="ve-toggle" :aria-label="t('View')">
          <button type="button" :class="{ on: !visual }" :aria-pressed="!visual" @click="setView('form')">{{ t('Form') }}</button>
          <button type="button" :class="{ on: visual }" :aria-pressed="visual" @click="setView('visual')">{{ t('Visual') }}</button>
        </fieldset>
        <GTButton variant="outlined" size="sm" :disabled="!ed.canUndo.value" :aria-label="t('Undo')" @click="ed.undo()">{{ t('Undo') }}</GTButton>
        <GTButton variant="outlined" size="sm" :disabled="!ed.canRedo.value" :aria-label="t('Redo')" @click="ed.redo()">{{ t('Redo') }}</GTButton>
        <GTButton v-if="canEdit" variant="outlined" size="sm" @click="duplicate">{{ t('Duplicate') }}</GTButton>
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
        <GTButton variant="link" size="sm" @click="navigateTo('/')">{{ t('Choose a project') }}</GTButton>
      </GTAlert>
      <GTAlert v-if="ed.notice.value" :variant="ed.notice.value.kind" dismissible :close-label="t('Close')" @close="ed.notice.value = null">
        {{ t(ed.notice.value.text) }}
        <GTButton v-if="ed.notice.value.retry" variant="link" size="sm" @click="ed.notice.value.retry()">{{ t('Try again') }}</GTButton>
      </GTAlert>
      <!-- The rules the saved draft breaks block publishing only (US-R244). -->
      <GTAlert v-if="ed.problems.value.length" variant="warning" :heading="t('Fix this before publishing')">
        <ul class="ed__missing">
          <li v-for="(p, i) in ed.problems.value" :key="i">
            <GTButton v-if="p.path" variant="link" size="sm" @click="select(p.path)">{{ textOf(p) }}</GTButton>
            <span v-else>{{ textOf(p) }}</span>
          </li>
        </ul>
      </GTAlert>
      <GTAlert v-if="deleteError" variant="error">{{ deleteError }}</GTAlert>
      <p v-if="visual && envelopeError" class="rz-field__hint" style="color: var(--rz-danger); margin: 0 0 8px">
        {{ envelopeError }}
      </p>

      <template v-if="visual">
        <div class="ve-canvas">
          <VisualPreview
            v-model:locale="locale"
            :settings="previewSettings ?? { previewUrl: '', previewOrigin: '', previewReady: false }"
            :type="doc.type"
            :slug="ed.current.value.slug"
            :envelope="envelope"
            :selected="selectedInPreview"
            :doc-fields="docType?.fields || []"
            :block-defs="sch?.blocks || []"
            :selected-key="selectedKey"
            :can-edit="canEdit"
            @select="onPreviewSelect"
            @select-key="onPreviewSelectKey"
            @text="onPreviewText"
            @back="setView('form')"
          >
            <template #editor>
              <div ref="editorPane" class="ve-editor" @click="onEditorPick" @focusin="onEditorPick">
                <FieldForm :fields="docType?.fields || []" :values="body" :block-defs="sch?.blocks || []" @update="setField" />
              </div>
            </template>
          </VisualPreview>
        </div>
      </template>

      <div v-else ref="editorPane" class="ve-form" @click="onEditorPick" @focusin="onEditorPick">
        <FieldForm :fields="docType?.fields || []" :values="body" :block-defs="sch?.blocks || []" @update="setField" />
        <p v-if="!docType" class="rz-field__hint">{{ t('Unknown document type "{type}": not in the schema.', { type: doc.type }) }}</p>
      </div>
    </div>
    <EditorRail
      :doc="doc"
      :title="ed.current.value.title"
      :slug="ed.current.value.slug"
      :body="body"
      :component-key="selectedKey"
      :locale="locale"
      :can-edit="canEdit"
      :slug-locked="!!docType?.singleton"
      :members="members"
      :can-resolve="canResolve"
      @update:title="(v: string) => setMeta('title', v)"
      @update:slug="(v: string) => setMeta('slug', v)"
      @restore="(v: number) => ed.restore(v)"
    />

    <!-- Hosts the media library for asset fields until the shell's Media overlay does. -->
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
    <GTConfirmDialog
      :open="leave.asking.value"
      :title="t('Leave without saving?')"
      :message="t('Your unsaved changes will be lost.')"
      :confirm-label="t('Leave')"
      :cancel-label="t('Stay')"
      destructive
      @update:open="(v: boolean) => { if (!v) leave.settle(false) }"
      @confirm="leave.settle(true)"
    />
  </div>
  <p v-else class="rz-field__hint">{{ t('Loading…') }}</p>
</template>

<style scoped>
.ed { display: flex; gap: 16px; min-height: calc(100vh - 56px); }
.ed__tree { width: 240px; flex: none; border-right: 1px solid var(--rz-border); padding-right: 12px; overflow-y: auto; }
.ed__main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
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
.ve-editor {
  padding-left: 8px;
}
.ve-form {
  max-width: 720px;
  margin-top: 16px;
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
.ve-layout {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 56px);
}
.ve-canvas {
  flex: 1;
  min-height: 0;
  margin-top: 8px;
}
/* Prototype: .pv__blk--on, the selected block card. */
.ve-editor :deep(.ve-blk-on) {
  border-color: var(--rz-primary);
  box-shadow: 0 0 0 2px color-mix(in srgb, var(--rz-primary) 25%, transparent);
}
.ve-editor :deep(.ve-on > .rz-field__label) {
  color: var(--rz-primary);
}
@media (max-width: 1100px) {
  .ve-layout {
    height: auto;
  }
  .ve-canvas {
    height: 90vh;
  }
}
</style>
