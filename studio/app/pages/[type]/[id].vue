<script setup lang="ts">
// Generic schema-driven document editor: fetch the doc + its doc-type schema,
// render one SchemaField per field, save (PUT) / publish. Same editor for every
// content type — the "one editor, many domains" core.
//
// Visual mode (prototype #4, docs/design/resotone/prototypes/preview-split-screen.html)
// splits the canvas: the form in a 290px editor column, the tenant's frontend in
// draft mode next to it, updated live from the unsaved body. Selection works
// both ways: click an element in the preview → its block/field is selected in
// the editor; click or focus a block/field in the editor → it is selected in
// the preview.
import { GTAlert, GTButton } from '@grundtone/vue'
import { bodyToEnvelopePath, envelopeToBodyPath } from '~/utils/visualEditing'
import { problemsFrom, problemText, type Problem } from '~/utils/components'

const { t } = useT()
const route = useRoute()
const router = useRouter()
const id = computed(() => route.params.id as string)
const { schema, getDocument, updateDocument, publishDocument, documentProblems, deleteDocument, getPreviewSettings, previewEnvelope } =
  useResonans()

const { data: sch } = await useAsyncData('schema-edit', () => schema())
const { data: doc, refresh } = await useAsyncData(() => `doc-${id.value}`, () => getDocument(id.value), { watch: [id] })

const docType = computed(() => sch.value?.docTypes.find((d) => d.type === doc.value?.type))
// The prototype's page: the block list leads, the other fields sit under
// "Details" (open when the type has no blocks to lead with).
const blockFields = computed(() => (docType.value?.fields || []).filter((f) => f.type === 'blocks'))
const otherFields = computed(() => (docType.value?.fields || []).filter((f) => f.type !== 'blocks'))
const typeLabel = (type: string) => {
  const words = type.replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase()
  return words.charAt(0).toUpperCase() + words.slice(1)
}
const blocksField = computed(() => docType.value?.fields.find((f) => f.type === 'blocks')?.name)
const body = ref<Record<string, unknown>>({})
watch(doc, (d) => { body.value = d ? { ...d.body } : {} }, { immediate: true })

const saving = ref(false)
const msg = ref('')

// 🔴 A REFUSED SAVE KEEPS WHAT WAS TYPED (US-R057). When access changed under
// the editor (403: role lowered or removed; 404: project or page gone), the
// form stays as it is and says why. Nothing redirects or reloads until the
// person leaves; then the projects overview is one click away. Any other
// failure, a 409 conflict included, is the message it always was.
const refusal = ref('')
function refused(e: unknown): boolean {
  const status = errorStatus(e)
  const why = saveRefusal(t, status)
  if (!why) return false
  refusal.value = why
  msg.value = ''
  track('editor.save_refused', { status: status ?? 0 })
  return true
}

async function save() {
  if (!doc.value) return
  saving.value = true
  msg.value = ''
  try {
    await updateDocument(doc.value.id, { body: body.value })
    msg.value = t('Saved')
    refusal.value = ''
    await refresh()
  } catch (e) {
    if (!refused(e)) msg.value = t('Error: {message}', { message: (e as Error).message })
  } finally {
    saving.value = false
  }
}

// 🔴 DELETING MOVES TO A BIN, IT DOES NOT ERASE. So this asks once and says what
// actually happens: "can be restored" is the difference between a warning people
// read and one they click past.
const deleting = ref(false)
async function remove() {
  if (!doc.value || deleting.value) return
  const ok = confirm(
    `${t('Move "{title}" to the bin?', { title: doc.value.title })}\n\n${t('It disappears from the list and from your sites right away. You can restore it from the Bin filter in Content.')}`,
  )
  if (!ok) return
  deleting.value = true
  try {
    await deleteDocument(doc.value.id)
    await navigateTo('/content')
  } catch (e: unknown) {
    msg.value = t('Could not delete: {message}', { message: (e as { message?: string })?.message ?? t('unknown error') })
  } finally {
    deleting.value = false
  }
}

// The rules of the document's component that the saved draft breaks. They
// block publishing only: the draft is saved either way (US-R244).
const problems = ref<Problem[]>([])
async function loadProblems() {
  if (!doc.value) return
  problems.value = await documentProblems(doc.value.id).catch(() => [])
}
watch(() => doc.value?.updatedAt, loadProblems, { immediate: true })

async function publish() {
  if (!doc.value) return
  try {
    await updateDocument(doc.value.id, { body: body.value })
    await publishDocument(doc.value.id)
    problems.value = []
    await refresh()
    msg.value = t('Published')
    refusal.value = ''
  } catch (e) {
    const found = problemsFrom(e)
    if (found.length) {
      problems.value = found
      msg.value = t('Saved, not published')
      await refresh()
      return
    }
    if (!refused(e)) msg.value = t('Error: {message}', { message: (e as Error).message })
  }
}

// ⌘S and ⌘⇧P, and "Publish this page" in ⌘K (US-R104, US-R105). The page's
// title names it under an overlay (US-R101).
useEditorCommands().register({ save: () => void save(), publish: () => void publish() })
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
let timer: ReturnType<typeof setTimeout> | undefined
function scheduleEnvelope() {
  if (!visual.value || !doc.value) return
  clearTimeout(timer)
  timer = setTimeout(async () => {
    const mine = ++seq
    try {
      const env = await previewEnvelope({
        type: doc.value!.type,
        slug: doc.value!.slug,
        title: doc.value!.title,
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
}
watch([body, visual, locale], scheduleEnvelope, { deep: true, immediate: true })
onBeforeUnmount(() => clearTimeout(timer))

// Selection, kept as a BODY path ("body.2.heading"). The editor marks the field
// and its block; the preview gets the envelope path.
const editorPane = ref<HTMLElement | null>(null)
const selected = ref<string | null>(null)
const selectedInPreview = computed(() =>
  selected.value ? bodyToEnvelopePath(selected.value, blocksField.value) : null,
)

function fieldEl(path: string) {
  return editorPane.value?.querySelector<HTMLElement>(`[data-field-path="${CSS.escape(path)}"]`) ?? null
}

// Preview click → nearest ancestor that has a field in the editor (a click on a
// block's inner element without its own field lands on the block).
function onPreviewSelect(envPath: string) {
  const bodyPath = envelopeToBodyPath(envPath, blocksField.value)
  if (!bodyPath) return
  const segs = bodyPath.split('.')
  for (let n = segs.length; n > 0; n--) {
    const p = segs.slice(0, n).join('.')
    const el = fieldEl(p)
    if (el) {
      // A collapsed block row opens when its element is picked in the preview.
      const row = el.closest<HTMLElement>('.rz-be__block')?.querySelector<HTMLElement>('.rz-be__row')
      if (row?.getAttribute('aria-expanded') === 'false') row.click()
      selected.value = p
      el.scrollIntoView({ block: 'center', behavior: 'smooth' })
      el.querySelector<HTMLElement>('input, textarea, [contenteditable="true"]')?.focus({ preventScroll: true })
      return
    }
  }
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
  <div v-if="doc" :class="{ 've-layout': visual }">
    <header class="ve-head">
      <nav class="ve-crumb" :aria-label="t('Breadcrumb')">
        <NuxtLink :to="`/${doc.type}`">{{ typeLabel(doc.type) }}</NuxtLink>
        <span aria-hidden="true"> / </span>
        <span class="ve-crumb__here">{{ doc.title }}</span>
      </nav>
      <span class="ve-msg" role="status">{{ msg }}</span>
      <fieldset class="ve-toggle" :aria-label="t('View')">
        <button type="button" :class="{ on: !visual }" :aria-pressed="!visual" @click="setView('form')">{{ t('Form') }}</button>
        <button type="button" :class="{ on: visual }" :aria-pressed="visual" @click="setView('visual')">{{ t('Visual') }}</button>
      </fieldset>
      <button class="rz-btn rz-btn--danger" :disabled="deleting" :title="t('Move to the bin')" @click="remove">
        {{ deleting ? t('Deleting…') : t('Delete') }}
      </button>
      <button class="rz-btn" :disabled="saving" @click="save">{{ t('Save') }}</button>
      <button class="rz-btn rz-btn--primary" @click="publish">{{ t('Publish') }}</button>
    </header>
    <GTAlert v-if="refusal" variant="warning" class="ve-refusal">
      {{ refusal }}
      <GTButton variant="link" size="sm" @click="navigateTo('/')">{{ t('Choose a project') }}</GTButton>
    </GTAlert>
    <GTAlert
      v-if="problems.length"
      variant="warning"
      :heading="t('Fix this before publishing')"
      class="ve-problems"
    >
      <ul>
        <li v-for="(p, i) in problems" :key="i">{{ problemText(p, docType?.fields || []) }}</li>
      </ul>
    </GTAlert>
    <p v-if="visual && envelopeError" class="rz-field__hint" style="color: var(--rz-danger); margin: 0 0 8px">
      {{ envelopeError }}
    </p>

    <template v-if="visual">
      <div class="ve-canvas">
        <VisualPreview
          v-model:locale="locale"
          :settings="previewSettings ?? { previewUrl: '', previewOrigin: '', previewReady: false }"
          :type="doc.type"
          :slug="doc.slug"
          :envelope="envelope"
          :selected="selectedInPreview"
          :doc-fields="docType?.fields || []"
          :block-defs="sch?.blocks || []"
          @select="onPreviewSelect"
          @back="setView('form')"
        >
          <template #editor>
            <div ref="editorPane" class="ve-editor" @click="onEditorPick" @focusin="onEditorPick">
              <div class="ve-title">
                <span class="ve-tile" aria-hidden="true">{{ (doc.title || '?').slice(0, 1) }}</span>
                <h1>{{ doc.title }}</h1>
                <p class="ve-meta">{{ doc.status }} · {{ doc.slug }}</p>
              </div>
              <div class="ve-blocks">
              <SchemaField
                v-for="f in blockFields"
                :key="f.name"
                :field="f"
                :path="f.name"
                :block-defs="sch?.blocks || []"
                :model-value="body[f.name]"
                @update:model-value="(v: unknown) => (body[f.name] = v)"
              />
              </div>
              <details v-if="otherFields.length" class="ve-details" :open="!blockFields.length">
                <summary>{{ t('Details') }}</summary>
                <SchemaField
                  v-for="f in otherFields"
                  :key="f.name"
                  :field="f"
                  :path="f.name"
                  :block-defs="sch?.blocks || []"
                  :model-value="body[f.name]"
                  @update:model-value="(v: unknown) => (body[f.name] = v)"
                />
              </details>
            </div>
          </template>
        </VisualPreview>
      </div>
    </template>

    <div v-else class="ve-form">
      <div class="ve-title">
        <span class="ve-tile" aria-hidden="true">{{ (doc.title || '?').slice(0, 1) }}</span>
        <h1>{{ doc.title }}</h1>
        <p class="ve-meta">{{ doc.status }} · {{ doc.slug }}</p>
      </div>
      <SchemaField
        v-for="f in docType?.fields || []"
        :key="f.name"
        :field="f"
        :path="f.name"
        :block-defs="sch?.blocks || []"
        :model-value="body[f.name]"
        @update:model-value="(v: unknown) => (body[f.name] = v)"
      />
      <p v-if="!docType" class="rz-field__hint">{{ t('Unknown document type "{type}": not in the schema.', { type: doc.type }) }}</p>
    </div>
  </div>
  <p v-else class="rz-field__hint">{{ t('Loading…') }}</p>
</template>

<style scoped>
.ve-refusal {
  margin: 0 0 12px;
}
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
  color: var(--rz-text);
}
.ve-msg {
  color: var(--rz-text-muted);
  font-size: 14px;
}
.ve-title {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin-bottom: 16px;
}
.ve-tile {
  width: 64px;
  height: 64px;
  border-radius: 16px;
  background: var(--rz-gold);
  color: var(--rz-navy);
  font-family: var(--rz-font-display);
  font-weight: 600;
  font-size: 30px;
  display: flex;
  align-items: center;
  justify-content: center;
  text-transform: uppercase;
}
.ve-title h1 {
  margin: 12px 0 0;
  font-size: 40px;
  line-height: 1.1;
  font-weight: 600;
  letter-spacing: -0.02em;
}
.ve-meta {
  margin: 0;
  color: var(--rz-text-muted);
  font-size: 14px;
}
.ve-editor {
  padding-left: 8px;
}
/* The block list leads without a field label, as in the prototype. */
.ve-blocks > :deep(.rz-field > .rz-field__label) {
  display: none;
}
.ve-details {
  margin-top: 24px;
  border-top: 1px solid var(--rz-border);
  padding-top: 12px;
}
.ve-details > summary {
  cursor: pointer;
  min-height: 44px;
  display: flex;
  align-items: center;
  font-weight: 600;
  color: var(--rz-text);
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

<style scoped>
/* The only destructive action in the editor: it must not look like Save. */
.rz-btn--danger {
  color: #b3261e;
  border-color: color-mix(in srgb, #b3261e 35%, var(--rz-border));
}
.rz-btn--danger:hover:not(:disabled) {
  background: color-mix(in srgb, #b3261e 8%, transparent);
}
</style>
