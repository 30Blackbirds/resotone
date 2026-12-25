<script setup lang="ts">
// The media library's body, for the shell's Media overlay to host (and for the
// /assets page until it does). Self-contained: it fetches through useResonans
// and owns no frame, menu or shortcut.
//
// mode 'browse' (US-R270–R289): folders, search, filters, upload, details.
// mode 'choose' (US-R290): the same library, where clicking files picks them
// and "Choose" emits them; useMediaOverlay settles the caller's promise.
import { formatBytes } from '@grundtone/utils'
import {
  GTAlert,
  GTButton,
  GTCheckbox,
  GTConfirmDialog,
  GTDropZone,
  GTFileUpload,
  GTMediaGrid,
  GTSearchField,
  GTTag,
  type FileUploadProgress,
  type MediaId,
  type MediaItem,
} from '@grundtone/vue'
import { uploadTexts } from '~/utils/uploadTexts'
import {
  appendPage,
  checkUpload,
  KIND_FILTERS,
  kindOf,
  needsAlt,
  problemOf,
  sizeLine,
  type KindFilter,
  type MediaAsset,
  type MediaFolder,
  type MediaProblem,
  type MediaRules,
} from '~/utils/media'

const props = withDefaults(
  defineProps<{
    mode?: 'browse' | 'choose'
    /** In choose mode: only this kind can be picked, and the filter starts there. */
    kind?: KindFilter
    multiple?: boolean
    startUpload?: boolean
    /** False for a Viewer: browse and download only (US-R291). */
    canEdit?: boolean
    /** True for an Admin: a file in the bin can be deleted permanently. */
    canPurge?: boolean
  }>(),
  { mode: 'browse', kind: '', multiple: false, startUpload: false, canEdit: true, canPurge: false },
)
const emit = defineEmits<{ choose: [MediaAsset[]]; cancel: []; count: [number] }>()
const { t, locale } = useT()
const api = useResonans()

const PAGE = 60
const folders = ref<MediaFolder[]>([])
/** The open folder; whoever hosts the library may keep it (US-R276). */
const folder = defineModel<string | null>('folder', { default: null })
const query = ref('')
const kindFilter = ref<KindFilter>(props.kind)
const unused = ref(false)
const bin = ref(false)
const assets = ref<MediaAsset[]>([])
const total = ref(0)
const next = ref<string | null>(null)
const rules = ref<MediaRules>({ maxBytes: 0, allowedTypes: [], requireAlt: false })
const loading = ref(false)
const problem = ref<MediaProblem | null>(null)
const open = ref<MediaAsset | null>(null)
const picked = ref<MediaAsset[]>([])

const kindLabel = (k: KindFilter) =>
  ({ '': t('All'), image: t('Images'), document: t('Documents'), video: t('Videos'), audio: t('Audio') })[k]

async function loadFolders() {
  try {
    folders.value = await api.listFolders()
    // Someone else may have deleted the folder since it was open here.
    if (!folders.value.some((f) => f.id === folder.value)) folder.value = null
  } catch (e) {
    problem.value = problemOf(e)
  }
}

let seq = 0
async function load(more = false) {
  const mine = ++seq
  loading.value = true
  problem.value = null
  try {
    const page = await api.listAssets({
      folder: folder.value,
      q: query.value,
      kind: kindFilter.value,
      unused: unused.value,
      deleted: bin.value ? 'only' : undefined,
      cursor: more ? (next.value ?? undefined) : undefined,
      limit: PAGE,
    })
    rules.value = page.rules
    if (mine !== seq) return // a newer search answered first
    assets.value = more ? appendPage(assets.value, page.assets) : page.assets
    total.value = page.total
    next.value = page.nextCursor
    emit('count', page.total)
  } catch (e) {
    if (mine === seq) problem.value = problemOf(e)
  } finally {
    if (mine === seq) loading.value = false
  }
}

/** The first answer about the project's rules, or that there is none: a file
 *  chosen before it is checked against them once they are known. */
let rulesKnown: Promise<void> | undefined
onMounted(() => {
  loadFolders()
  rulesKnown = load()
})
watch([folder, kindFilter, unused, bin], () => load())
// GTSearchField waits 250 ms after the last key before it changes the query.
watch(query, () => load())

// ---- folders ----
async function folderCall(fn: () => Promise<unknown>) {
  problem.value = null
  try {
    await fn()
  } catch (e) {
    problem.value = problemOf(e)
  }
  await loadFolders()
}
const createFolder = (name: string) => folderCall(() => api.createFolder(name))
const renameFolder = (id: string, name: string) => folderCall(() => api.renameFolder(id, name))
const folderToDelete = ref<MediaFolder | null>(null)
async function deleteFolder() {
  const f = folderToDelete.value
  folderToDelete.value = null
  if (!f) return
  await folderCall(() => api.deleteFolder(f.id))
  if (folder.value === f.id && !problem.value) folder.value = null
}
async function moveTo(target: string | null, ids: string[]) {
  problem.value = null
  try {
    for (const id of ids) replaced(await api.patchAsset(id, { folderId: target }))
  } catch (e) {
    problem.value = problemOf(e)
  }
  await loadFolders()
  if (folder.value) await load()
}

// ---- upload ----
interface Upload {
  id: number
  file: File
  progress: number
  state: 'sending' | 'done' | 'refused'
  message?: string
  /** The project's rules refuse the file, so sending it again cannot help. */
  final?: boolean
}
const uploads = ref<Upload[]>([])
let uploadSeq = 0
/** One row per file in GTFileUpload: its bar, "Uploaded", or why it failed. A file
 *  the project's rules refuse has no retry, since sending it again cannot help. */
const uploadRows = computed<FileUploadProgress[]>(() =>
  uploads.value.map((u) => ({
    id: u.id,
    name: u.file.name,
    progress: u.progress,
    error: u.state === 'refused' ? u.message : undefined,
    retryable: !u.final,
  })),
)
const showUpload = ref(props.startUpload)

const tooLarge = (maxBytes: number) => t('Larger than {max}, the limit for this project.', { max: formatBytes(maxBytes, locale) })
const wrongType = () => t('This type of file is not allowed in this project.')
function refusal(file: File): string | null {
  const r = checkUpload(file, rules.value)
  if (!r) return null
  return r.reason === 'too_large' ? tooLarge(r.maxBytes) : wrongType()
}
/** Why the server refused a file, in the words used here when it is one of the
 *  project's rules: they are unknown when the library could not be read. */
function serverRefusal(e: unknown): string {
  const p = problemOf(e)
  return p.maxBytes ? tooLarge(p.maxBytes) : p.allowed ? wrongType() : p.message
}

/** Sends one file, its row showing the progress; the asset, or null when refused. */
async function send(u: Upload): Promise<MediaAsset | null> {
  Object.assign(u, { state: 'sending', progress: 0, message: undefined })
  await rulesKnown
  const early = refusal(u.file)
  if (early) {
    Object.assign(u, { state: 'refused', message: early, final: true })
    return null
  }
  try {
    const a = await api.uploadAsset(u.file, folder.value, (f) => (u.progress = f))
    Object.assign(u, { state: 'done', progress: 1 })
    return a
  } catch (e) {
    Object.assign(u, { state: 'refused', message: serverRefusal(e) })
    return null
  }
}

async function uploadFiles(files: File[]) {
  showUpload.value = true // the rows show each file's progress
  const rows = files.map((file) => reactive<Upload>({ id: ++uploadSeq, file, progress: 0, state: 'sending' }))
  uploads.value.push(...rows)
  await afterUpload((await Promise.all(rows.map(send))).filter((a): a is MediaAsset => !!a))
}

/** The upload box takes the files dropped on it itself, and the drop goes on to
 *  the library around it, which then leaves them. */
let tookDrop = false
function dropped(files: File[]) {
  if (!tookDrop) void uploadFiles(files)
  tookDrop = false
}

async function retryUpload(id: string | number) {
  const u = uploads.value.find((x) => x.id === id)
  if (u) await afterUpload([await send(u)].filter((a): a is MediaAsset => !!a))
}

async function afterUpload(uploaded: MediaAsset[]) {
  if (!uploaded.length) return
  await Promise.all([load(), loadFolders()])
  const asking = toDescribe.value.length > 0
  if (props.canEdit) toDescribe.value.push(...uploaded.filter(needsAlt))
  if (!asking && toDescribe.value.length) open.value = toDescribe.value[0]!
  if (props.mode === 'choose' && !props.multiple && uploaded.length === 1) toggle(uploaded[0]!)
}
// The images just uploaded without alt text, asked about one at a time in the
// details (US-R275): saving the text or closing the details asks for the next.
const toDescribe = ref<MediaAsset[]>([])
function closeDetails() {
  toDescribe.value.shift()
  open.value = toDescribe.value[0] ?? null
}

// "Upload", and the shell's "Upload media" (New menu, Go to), call this from the
// person's own click, so the browser opens its file picker (US-R276).
const filePicker = ref<HTMLInputElement | null>(null)
function pickFiles() {
  showUpload.value = true
  filePicker.value?.click()
}
function onPicked(e: Event) {
  const input = e.target as HTMLInputElement
  const files = [...(input.files ?? [])]
  input.value = ''
  if (files.length) uploadFiles(files)
}
defineExpose({ pickFiles })
function clearUploads() {
  uploads.value = uploads.value.filter((u) => u.state === 'sending')
  showUpload.value = uploads.value.length > 0
}

// ---- tiles ----
function choosable(a: MediaAsset) {
  return !a.deletedAt && (!props.kind || kindOf(a.mime) === props.kind)
}
function toggle(a: MediaAsset) {
  if (!choosable(a)) return
  const has = picked.value.some((p) => p.id === a.id)
  if (props.multiple) picked.value = has ? picked.value.filter((p) => p.id !== a.id) : [...picked.value, a]
  else picked.value = has ? [] : [a]
}

const picture = useAssetPictures(() => assets.value)
/** The files as GTMediaGrid's tiles, an image cropped round its focus point. */
const tiles = computed<MediaItem[]>(() =>
  assets.value.map((a) => ({
    id: a.id,
    name: a.filename,
    alt: a.alt,
    src: picture(a),
    focus: a.focus,
    meta: sizeLine(a, locale),
    disabled: props.mode === 'choose' && !choosable(a),
  })),
)
const byId = computed(() => new Map(assets.value.map((a) => [a.id, a])))
/** Browse: the file whose details are open. Choose: the files picked. */
const gridSelected = computed<MediaId[] | MediaId | null>(() =>
  props.mode === 'choose' ? (props.multiple ? picked.value.map((p) => p.id) : (picked.value[0]?.id ?? null)) : (open.value?.id ?? null),
)
function onSelect(v: MediaId | MediaId[] | null) {
  const ids = (Array.isArray(v) ? v : v === null ? [] : [v]).map(String)
  const chosen = ids.map((id) => byId.value.get(id)).filter((a): a is MediaAsset => !!a && choosable(a))
  toDescribe.value = [] // the person went on to something else
  if (props.mode === 'choose') picked.value = chosen
  else open.value = chosen[0] ?? (ids.length ? (byId.value.get(ids[0]!) ?? null) : null)
}
/** A double click picks that one file and chooses at once. */
function onDoubleClick(e: MouseEvent) {
  if (props.mode !== 'choose') return
  const tile = (e.target as HTMLElement).closest('[role="option"]')
  const all = tile ? [...(tile.parentElement?.querySelectorAll('[role="option"]') ?? [])] : []
  const a = assets.value[all.indexOf(tile!)]
  if (a && choosable(a)) emit('choose', [a])
}

function replaced(a: MediaAsset) {
  assets.value = assets.value.map((x) => (x.id === a.id ? a : x))
  if (open.value?.id === a.id) open.value = a
  picked.value = picked.value.map((x) => (x.id === a.id ? a : x))
}
function removed(a: MediaAsset) {
  assets.value = assets.value.filter((x) => x.id !== a.id)
  total.value = Math.max(0, total.value - 1)
  if (open.value?.id === a.id) closeDetails()
  loadFolders()
}
function changed(a: MediaAsset) {
  // A restore or a move out of the folder shown takes the file out of this view.
  if ((bin.value && !a.deletedAt) || (folder.value && a.folderId !== folder.value)) removed(a)
  else replaced(a)
  if (toDescribe.value[0]?.id === a.id && !needsAlt(a)) {
    toDescribe.value.shift()
    if (toDescribe.value[0]) open.value = toDescribe.value[0]
  }
  loadFolders()
}
</script>

<template>
  <GTDropZone class="ml" :disabled="!canEdit || bin" @files="dropped">
    <div class="ml__side">
      <MediaFolderList
        :folders="folders"
        :selected="folder"
        :can-edit="canEdit"
        @select="(id: string | null) => ((folder = id), (bin = false))"
        @create="createFolder"
        @rename="renameFolder"
        @remove="(f: MediaFolder) => (folderToDelete = f)"
        @drop="moveTo"
      />
      <GTCheckbox v-model="bin" :label="t('Bin')" class="ml__check" />
    </div>

    <div class="ml__main">
      <div class="ml__bar">
        <GTSearchField v-model="query" :label="t('Search media')" :placeholder="t('Search by name, alt text or tag')" :button-label="t('Search')" :debounce="250" />
        <GTButton v-if="canEdit && !bin" type="button" variant="primary" @click="pickFiles">{{ t('Upload') }}</GTButton>
      </div>
      <div class="ml__filters" role="group" :aria-label="t('Show')">
        <!-- Each is a switch of its own; GTTag alone calls itself an option of a list. -->
        <GTTag
          v-for="k in KIND_FILTERS"
          :key="k"
          role="button"
          :aria-pressed="kindFilter === k"
          :aria-selected="undefined"
          :label="kindLabel(k)"
          :value="k"
          :selected="kindFilter === k"
          :disabled="!!kind && k !== kind"
          size="sm"
          @click="kindFilter = k"
        />
        <GTTag role="button" :aria-pressed="unused" :aria-selected="undefined" :label="t('Unused')" :selected="unused" size="sm" @click="unused = !unused" />
        <span class="ml__total" role="status">{{ t('{n} files', { n: total }) }}</span>
      </div>

      <input ref="filePicker" type="file" multiple hidden @change="onPicked" />
      <div v-if="showUpload && canEdit && !bin" class="ml__upload" @drop="(e: DragEvent) => (tookDrop = e.defaultPrevented)">
        <GTFileUpload
          multiple
          :label="t('Add files')"
          :help-text="rules.maxBytes ? t('Up to {max} per file. You can also drop files on the library.', { max: formatBytes(rules.maxBytes, locale) }) : ''"
          v-bind="uploadTexts(t, locale)"
          :uploads="uploadRows"
          :upload-progress-label="(name: string) => t('Uploading {name}', { name })"
          :upload-done-label="t('Uploaded')"
          :retry-label="t('Try again')"
          @change="uploadFiles"
          @retry="retryUpload"
        />
        <GTButton v-if="uploads.some((u) => u.state !== 'sending')" type="button" variant="link" @click="clearUploads">{{ t('Clear list') }}</GTButton>
      </div>

      <GTAlert v-if="problem" variant="error" role="alert">{{ problem.message }}</GTAlert>

      <p v-if="!loading && !assets.length" class="ml__empty">
        {{ query || kindFilter || unused ? t('No files match.') : bin ? t('The bin is empty.') : t('No files yet. Upload the first one.') }}
      </p>

      <GTMediaGrid
        :items="tiles"
        :selected="gridSelected"
        :multiple="mode === 'choose' && multiple"
        :loading="loading && !assets.length"
        :draggable="canEdit && !bin"
        :label="t('Files')"
        class="ml__grid"
        @update:selected="onSelect"
        @dblclick="onDoubleClick"
      >
        <template #icon="{ item }">
          <span class="ml__ext">{{ (item.name.split('.').pop() || '').slice(0, 4).toUpperCase() }}</span>
        </template>
        <template #badge="{ item }">
          <span v-if="byId.get(String(item.id)) && needsAlt(byId.get(String(item.id))!) && !byId.get(String(item.id))!.deletedAt" class="ml__flag">
            {{ t('No alt text') }}
          </span>
        </template>
      </GTMediaGrid>
      <GTButton v-if="next" type="button" variant="secondary" :loading="loading" @click="load(true)">{{ t('Show more') }}</GTButton>

      <footer v-if="mode === 'choose'" class="ml__choose">
        <span>{{ t('{n} chosen', { n: picked.length }) }}</span>
        <GTButton type="button" variant="secondary" @click="emit('cancel')">{{ t('Cancel') }}</GTButton>
        <GTButton type="button" variant="primary" :disabled="!picked.length" @click="emit('choose', picked)">{{ t('Choose') }}</GTButton>
      </footer>
    </div>

    <div v-if="open" class="ml__details">
      <MediaDetails :asset="open" :folders="folders" :can-edit="canEdit" :can-purge="canPurge" @changed="changed" @removed="removed" @close="closeDetails" />
    </div>

    <GTConfirmDialog
      :open="!!folderToDelete"
      :title="t('Delete the folder {name}?', { name: folderToDelete?.name ?? '' })"
      :message="t('Only an empty folder can be deleted. Files in the bin move to All media.')"
      :confirm-label="t('Delete')"
      :cancel-label="t('Cancel')"
      destructive
      @update:open="(v: boolean) => !v && (folderToDelete = null)"
      @confirm="deleteFolder"
    />
  </GTDropZone>
</template>

<style scoped>
.ml {
  display: grid;
  grid-template-columns: 200px minmax(0, 1fr) auto;
  gap: 20px;
  align-items: start;
}
.ml__side {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.ml__check {
  font-size: 13px;
  padding: 0 10px;
}
.ml__main {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}
.ml__bar {
  display: flex;
  gap: 10px;
  align-items: center;
}
.ml__bar > :first-child {
  flex: 1;
}
.ml__filters {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
}
.ml__total {
  margin-left: auto;
  font-size: 12px;
  color: var(--rz-text-muted, #5c636a);
}
.ml__empty {
  color: var(--rz-text-muted, #5c636a);
  font-size: 14px;
}
.ml__ext {
  margin: auto;
  font-size: 13px;
  font-weight: 700;
  color: var(--rz-text-muted);
}
.ml__flag {
  font-size: 10px;
  padding: 1px 6px;
  border-radius: 4px;
  background: rgb(0 0 0 / 65%);
  color: #fff;
}
.ml__choose {
  position: sticky;
  bottom: 0;
  z-index: var(--z-sticky);
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 10px;
  padding: 10px 0;
  background: var(--rz-bg, #fff);
}
.ml__choose > span {
  margin-right: auto;
  font-size: 13px;
}
.ml__details {
  width: 320px;
  position: sticky;
  top: 0;
  z-index: var(--z-sticky);
}
@media (max-width: 1100px) {
  .ml {
    grid-template-columns: 1fr;
  }
  .ml__details {
    width: auto;
    position: static;
  }
}
</style>
