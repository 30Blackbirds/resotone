<script setup lang="ts">
// The media library's body, for the shell's Media overlay to host (and for the
// /assets page until it does). Self-contained: it fetches through useResonans
// and owns no frame, menu or shortcut.
//
// mode 'browse' (US-R270–R289): folders, search, filters, upload, details.
// mode 'choose' (US-R290): the same library, where clicking files picks them
// and "Choose" emits them; useMediaOverlay settles the caller's promise. It
// shows only the kinds the field that asked takes, and says which.
import { formatBytes } from '@grundtone/utils'
import {
  GTAlert,
  GTBulkActionBar,
  GTButton,
  GTCheckbox,
  GTConfirmDialog,
  GTDropZone,
  GTFileUpload,
  GTMediaGrid,
  GTModal,
  GTSearchField,
  GTSelect,
  GTTag,
  type BulkActionState,
  type FileUploadProgress,
  type MediaId,
  type MediaItem,
} from '@grundtone/vue'
import { uploadTexts } from '~/utils/grundtoneTexts'
import {
  appendPage,
  checkUpload,
  FILE_KINDS,
  type FileKind,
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
    /** In choose mode: only these kinds are shown and can be picked; none is any. */
    kinds?: readonly FileKind[]
    multiple?: boolean
    startUpload?: boolean
    /** False for a Viewer: browse and download only (US-R291). */
    canEdit?: boolean
    /** True for an Admin: a file in the bin can be deleted permanently. */
    canPurge?: boolean
  }>(),
  { mode: 'browse', kinds: () => [], multiple: false, startUpload: false, canEdit: true, canPurge: false },
)
const emit = defineEmits<{ choose: [MediaAsset[]]; cancel: []; count: [number] }>()
const { t, locale } = useT()
const api = useResonans()

const PAGE = 60
const folders = ref<MediaFolder[]>([])
/** The open folder; whoever hosts the library may keep it (US-R276). */
const folder = defineModel<string | null>('folder', { default: null })
const query = ref('')
const kindFilter = ref<KindFilter>(props.kinds.length === 1 ? props.kinds[0]! : '')
const unused = ref(false)
const bin = ref(false)
const assets = ref<MediaAsset[]>([])
const total = ref(0)
const next = ref<string | null>(null)
const rules = ref<MediaRules>({ maxBytes: 0, allowedTypes: [], requireAlt: false })
const loading = ref(false)
const problem = ref<MediaProblem | null>(null)
const open = ref<MediaAsset | null>(null)
/** Choose: the files picked. Browse: the files selected, one or several. */
const picked = ref<MediaAsset[]>([])

const kindLabel = (k: KindFilter) =>
  ({ '': t('All'), image: t('Images'), document: t('Documents'), video: t('Videos'), audio: t('Audio') })[k]
const kindFilters = computed<KindFilter[]>(() => (props.kinds.length === 1 ? [...props.kinds] : ['', ...(props.kinds.length ? props.kinds : FILE_KINDS)]))
/** The kinds the field takes, as a list to read: "images and videos". */
const kindsTaken = computed(() =>
  new Intl.ListFormat(locale.value, { type: 'conjunction' }).format(props.kinds.map((k) => kindLabel(k).toLocaleLowerCase(locale.value))),
)

async function loadFolders() {
  try {
    folders.value = await api.listFolders()
    // Someone else may have deleted the folder since it was open here.
    if (!folders.value.some((f) => f.id === folder.value)) folder.value = null
  } catch (e) {
    problem.value = problemOf(t, e)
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
      kinds: kindFilter.value ? [kindFilter.value] : [...props.kinds],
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
    if (mine === seq) problem.value = problemOf(t, e)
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
watch([folder, kindFilter, unused, bin], () => {
  dropSelection()
  void load()
})
// GTSearchField waits 250 ms after the last key before it changes the query.
watch(query, () => {
  dropSelection()
  void load()
})
// Files that are no longer on screen are not moved or deleted with the others.
// What is picked for a field stays picked, so it can come from several folders.
function dropSelection() {
  if (props.mode === 'browse') picked.value = []
}

// ---- folders ----
async function folderCall(fn: () => Promise<unknown>) {
  problem.value = null
  try {
    await fn()
  } catch (e) {
    problem.value = problemOf(t, e)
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
  let moved = 0
  try {
    for (const id of ids) {
      replaced(await api.patchAsset(id, { folderId: target }))
      moved++
    }
  } catch (e) {
    problem.value = problemOf(t, e)
  }
  await loadFolders()
  if (folder.value) await load()
  return moved
}

// ---- several files (US-R279, US-R289) ----
const bulk = reactive({ state: 'idle' as BulkActionState, message: '', inUse: [] as string[], failed: '' })
/** Clicks add and take away, for those who have no Shift or Cmd key. */
const selecting = ref(false)
const canSelectSeveral = computed(() => props.mode === 'browse' && props.canEdit && !bin.value)
const several = computed(() => (canSelectSeveral.value && (selecting.value || picked.value.length > 1 || bulk.state === 'sending') ? picked.value : []))
const confirmingBulk = ref(false)
function clearSelection() {
  picked.value = []
  selecting.value = false
  Object.assign(bulk, { state: 'idle', message: '', inUse: [], failed: '' })
}
/** What is left after some failed stays selected, to try again. */
function keepSelected(files: MediaAsset[]) {
  picked.value = files
  selecting.value = files.length > 0
}
async function moveSeveral(target: string) {
  const files = several.value
  bulk.state = 'sending'
  const moved = await moveTo(target === TOP ? null : target, files.map((a) => a.id))
  keepSelected(files.slice(moved))
  Object.assign(bulk, { state: 'receipt', message: t('{n} of {total} files moved', { n: moved, total: files.length }) })
}
/** Moves the selected files to the bin. One in use stays, and is named; one
 *  that failed for another reason stays selected, to try again. */
async function deleteSeveral() {
  confirmingBulk.value = false
  const files = several.value
  const failed: MediaAsset[] = []
  Object.assign(bulk, { state: 'sending', inUse: [], failed: '' })
  for (const a of files) {
    try {
      removed(await api.deleteAsset(a.id))
    } catch (e) {
      const p = problemOf(t, e)
      if (p.code === 'asset_in_use') bulk.inUse.push(a.filename)
      else {
        failed.push(a)
        bulk.failed = p.message
      }
    }
  }
  keepSelected(failed)
  Object.assign(bulk, {
    state: 'receipt',
    message: t('{n} of {total} files moved to the bin', { n: files.length - failed.length - bulk.inUse.length, total: files.length }),
  })
}
const TOP = 'top'
const moveTargets = computed(() => [{ value: TOP, label: t('No folder') }, ...folders.value.map((f) => ({ value: f.id, label: f.name }))])

// ---- upload ----
interface Upload {
  id: number
  file: File
  progress: number
  state: 'sending' | 'done' | 'refused' | 'duplicate'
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
    error: u.message,
    retryable: !u.final,
  })),
)
const showUpload = ref(props.startUpload)

const tooLarge = (maxBytes: number) => t('Larger than {max}, the limit for this project.', { max: formatBytes(maxBytes, locale.value) })
const wrongType = () => t('This type of file is not allowed in this project.')
function refusal(file: File): string | null {
  const r = checkUpload(file, rules.value, props.kinds)
  if (!r) return null
  if (r.reason === 'too_large') return tooLarge(r.maxBytes)
  return r.reason === 'kind_not_allowed' ? t('This field takes {kinds} only.', { kinds: kindsTaken.value }) : wrongType()
}
/** Why the server refused a file, in the words used here when it is one of the
 *  project's rules: they are unknown when the library could not be read. */
function serverRefusal(e: unknown): string {
  const p = problemOf(t, e)
  return p.maxBytes ? tooLarge(p.maxBytes) : p.allowed ? wrongType() : p.message
}

/** Sends one file, its row showing the progress; the asset, or null when it was
 *  refused or the library has it already and the person has not been asked yet. */
async function send(u: Upload, keepDuplicate: boolean): Promise<MediaAsset | null> {
  Object.assign(u, { state: 'sending', progress: 0, message: undefined })
  await rulesKnown
  const early = refusal(u.file)
  if (early) {
    Object.assign(u, { state: 'refused', message: early, final: true })
    return null
  }
  try {
    const a = await api.uploadAsset(u.file, folder.value, (f) => (u.progress = f), keepDuplicate)
    Object.assign(u, { state: 'done', progress: 1 })
    return a
  } catch (e) {
    const { asset } = problemOf(t, e)
    if (asset) {
      Object.assign(u, { state: 'duplicate', message: t('Already in Media.') })
      duplicates.value.push({ upload: u, asset })
    } else Object.assign(u, { state: 'refused', message: serverRefusal(e) })
    return null
  }
}
async function sendAll(rows: Upload[], keepDuplicate = false) {
  const sent = await Promise.all(rows.map((u) => send(u, keepDuplicate)))
  await afterUpload(sent.filter((a): a is MediaAsset => !!a))
}

async function uploadFiles(files: File[]) {
  showUpload.value = true // the rows show each file's progress
  const rows = files.map((file) => reactive<Upload>({ id: ++uploadSeq, file, progress: 0, state: 'sending' }))
  uploads.value.push(...rows)
  await sendAll(rows)
}

/** Files whose content the library has already, asked about one at a time (US-R273). */
const duplicates = ref<{ upload: Upload; asset: MediaAsset }[]>([])
const duplicate = computed(() => duplicates.value[0])
const duplicatePicture = useAssetPictures(() => (duplicate.value ? [duplicate.value.asset] : []))
function takeExisting() {
  const { upload, asset } = duplicates.value.shift()!
  uploads.value = uploads.value.filter((u) => u.id !== upload.id)
  if (props.mode === 'choose') pick([asset])
  else open.value = asset
}
function uploadAnyway() {
  void sendAll([duplicates.value.shift()!.upload], true)
}

/** A picture pasted anywhere but in a text field is uploaded like a dropped one (US-R276). */
function onPaste(e: ClipboardEvent) {
  if (!props.canEdit || bin.value) return
  if ((e.target as Element | null)?.closest?.('input, textarea, [contenteditable]:not([contenteditable="false"])')) return
  const images = [...(e.clipboardData?.files ?? [])].filter((f) => kindOf(f.type) === 'image')
  if (!images.length) return
  e.preventDefault()
  void uploadFiles(images)
}
onMounted(() => document.addEventListener('paste', onPaste))
onBeforeUnmount(() => document.removeEventListener('paste', onPaste))

/** The upload box takes the files dropped on it itself, and the drop goes on to
 *  the library around it, which then leaves them. */
let tookDrop = false
function dropped(files: File[]) {
  if (!tookDrop) void uploadFiles(files)
  tookDrop = false
}

async function retryUpload(id: string | number) {
  const u = uploads.value.find((x) => x.id === id)
  if (u) await sendAll([u])
}

async function afterUpload(uploaded: MediaAsset[]) {
  if (!uploaded.length) return
  await Promise.all([load(), loadFolders()])
  const asking = toDescribe.value.length > 0
  if (props.canEdit) toDescribe.value.push(...uploaded.filter(needsAlt))
  if (!asking && toDescribe.value.length) open.value = toDescribe.value[0]!
  if (props.mode === 'choose') pick(uploaded)
}
/** What was just uploaded for a field is picked at once: every file when it
 *  takes several, the last when it takes one. */
function pick(files: MediaAsset[]) {
  const ok = files.filter(choosable)
  if (!ok.length) return
  const rest = picked.value.filter((p) => !ok.some((a) => a.id === p.id))
  picked.value = props.multiple ? [...rest, ...ok] : ok.slice(-1)
}
// The images just uploaded without alt text, asked about one at a time in the
// details (US-R275): Next image, or closing the details, asks for the next.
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
  return !a.deletedAt && (!props.kinds.length || props.kinds.includes(kindOf(a.mime)))
}
/** Several files can be marked in the grid. */
const multi = computed(() => (props.mode === 'choose' ? props.multiple : canSelectSeveral.value))
/** A plain click adds or takes away one file and leaves the others. */
const toggling = computed(() => (props.mode === 'choose' ? props.multiple : selecting.value))

const picture = useAssetPictures(() => assets.value)
/** The files as GTMediaGrid's tiles, an image cropped round its focus point. */
const tiles = computed<MediaItem[]>(() =>
  assets.value.map((a) => ({
    id: a.id,
    name: a.filename,
    alt: a.alt,
    src: picture(a),
    focus: a.focus,
    meta: sizeLine(t, a, locale.value),
    disabled: props.mode === 'choose' && !choosable(a),
  })),
)
const byId = computed(() => new Map(assets.value.map((a) => [a.id, a])))
const gridSelected = computed<MediaId[] | MediaId | null>(() => {
  // A file just uploaded has its details open without having been clicked.
  const ids = props.mode === 'browse' && open.value ? [open.value.id] : picked.value.map((p) => p.id)
  return multi.value ? ids : (ids[0] ?? null)
})
function onSelect(v: MediaId | MediaId[] | null) {
  const ids = (Array.isArray(v) ? v : v === null ? [] : [v]).map(String)
  const chosen = ids.map((id) => byId.value.get(id)).filter((a): a is MediaAsset => !!a && (props.mode === 'browse' || choosable(a)))
  toDescribe.value = [] // the person went on to something else
  Object.assign(bulk, { state: 'idle', message: '', inUse: [], failed: '' })
  // In the order they were picked, which is their order in a gallery.
  const kept = multi.value ? picked.value.filter((p) => ids.includes(p.id) || !byId.value.has(p.id)) : []
  picked.value = [...kept, ...chosen.filter((a) => !kept.some((k) => k.id === a.id))]
  if (props.mode === 'browse') open.value = !selecting.value && picked.value.length === 1 ? picked.value[0]! : null
}
const tileAt = (e: Event) => {
  const tile = (e.target as HTMLElement).closest('[role="option"]')
  return tile ? assets.value[[...tile.parentElement!.querySelectorAll('[role="option"]')].indexOf(tile)] : undefined
}
/** GTMediaGrid selects one file on a plain click; here it may add to the others. */
function onClickFirst(e: MouseEvent) {
  const a = toggling.value && !e.shiftKey && !e.metaKey && !e.ctrlKey ? tileAt(e) : undefined
  if (!a) return
  e.stopPropagation()
  const ids = picked.value.map((p) => p.id)
  onSelect(ids.includes(a.id) ? ids.filter((id) => id !== a.id) : [...ids, a.id])
}
/** Enter opens a file, as a click does; Space adds it to the selection. */
function onEnterFirst(e: KeyboardEvent) {
  const a = props.mode === 'browse' && !selecting.value ? tileAt(e) : undefined
  if (!a) return
  e.preventDefault()
  e.stopPropagation()
  onSelect([a.id])
}
/** A double click picks that one file and chooses at once. */
function onDoubleClick(e: MouseEvent) {
  if (props.mode !== 'choose' || props.multiple) return
  const a = tileAt(e)
  if (a && choosable(a)) emit('choose', [a])
}
const details = useTemplateRef<{ settled: () => Promise<unknown> }>('details')
/** Hands over the files as they are once what was typed about them is saved. */
async function choose() {
  await details.value?.settled()
  emit('choose', picked.value)
}

function replaced(a: MediaAsset) {
  assets.value = assets.value.map((x) => (x.id === a.id ? a : x))
  if (open.value?.id === a.id) open.value = a
  if (picked.value.some((x) => x.id === a.id)) picked.value = picked.value.map((x) => (x.id === a.id ? a : x))
}
function removed(a: MediaAsset) {
  assets.value = assets.value.filter((x) => x.id !== a.id)
  total.value = Math.max(0, total.value - 1)
  if (picked.value.some((x) => x.id === a.id)) picked.value = picked.value.filter((x) => x.id !== a.id)
  if (open.value?.id === a.id) closeDetails()
  loadFolders()
}
function changed(a: MediaAsset) {
  // A restore or a move out of the folder shown takes the file out of this view.
  if ((bin.value && !a.deletedAt) || (folder.value && a.folderId !== folder.value)) removed(a)
  else replaced(a)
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
        <GTTag
          v-for="k in kindFilters"
          :key="k"
          :label="kindLabel(k)"
          :value="k"
          :selected="kindFilter === k"
          size="sm"
          @click="kindFilter = k"
        />
        <GTTag :label="t('Unused')" :selected="unused" size="sm" @click="unused = !unused" />
        <GTTag v-if="canSelectSeveral" :label="t('Select several')" :selected="selecting" size="sm" @click="selecting ? clearSelection() : ((selecting = true), (open = null))" />
        <span class="ml__total" role="status">{{ t('{n} files', { n: total }) }}</span>
      </div>

      <p v-if="kinds.length" class="ml__takes">{{ t('This field takes {kinds} only.', { kinds: kindsTaken }) }}</p>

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

      <GTAlert v-if="bulk.inUse.length" variant="warning" role="alert">
        {{ t('Not deleted, because they are in use: {names}', { names: bulk.inUse.join(', ') }) }}
      </GTAlert>
      <GTAlert v-if="bulk.failed" variant="error" role="alert">{{ bulk.failed }}</GTAlert>

      <p v-if="!loading && !assets.length" class="ml__empty">
        {{ query || kindFilter || kinds.length || unused ? t('No files match.') : bin ? t('The bin is empty.') : t('No files yet. Upload the first one.') }}
      </p>

      <GTMediaGrid
        :items="tiles"
        :selected="gridSelected"
        :multiple="multi"
        :loading="loading && !assets.length"
        :draggable="canEdit && !bin"
        :label="t('Files')"
        class="ml__grid"
        @update:selected="onSelect"
        @click.capture="onClickFirst"
        @keydown.enter.exact.capture="onEnterFirst"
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

      <GTBulkActionBar
        v-if="mode === 'browse'"
        class="ml__bulk"
        :count="several.length"
        :label="several.length ? t('{n} selected', { n: several.length }) : ''"
        :state="bulk.state"
        :message="bulk.message || undefined"
        :selection-key="several.map((a) => a.id).join()"
        :clear-label="t('Clear selection')"
        :aria-label="t('Selected files')"
        @clear="clearSelection"
      >
        <template v-if="several.length">
          <label>
            <span class="rz-visually-hidden">{{ t('Move to folder') }}</span>
            <GTSelect model-value="" :placeholder="t('Move to folder')" :options="moveTargets" :disabled="bulk.state === 'sending'" @update:model-value="moveSeveral" />
          </label>
          <GTButton type="button" variant="negative" :disabled="bulk.state === 'sending'" @click="confirmingBulk = true">{{ t('Delete') }}</GTButton>
        </template>
      </GTBulkActionBar>

      <footer v-if="mode === 'choose'" class="ml__choose">
        <span>{{ t('{n} chosen', { n: picked.length }) }}</span>
        <GTButton type="button" variant="secondary" @click="emit('cancel')">{{ t('Cancel') }}</GTButton>
        <GTButton type="button" variant="primary" :disabled="!picked.length" @click="choose">{{ t('Choose') }}</GTButton>
      </footer>
    </div>

    <div v-if="open" class="ml__details">
      <div v-if="toDescribe.length > 1" class="ml__next">
        <span>{{ t('{n} more to describe', { n: toDescribe.length - 1 }) }}</span>
        <GTButton type="button" variant="secondary" size="sm" @click="closeDetails">{{ t('Next image') }}</GTButton>
      </div>
      <MediaDetails ref="details" :asset="open" :folders="folders" :can-edit="canEdit" :can-purge="canPurge" @changed="changed" @removed="removed" @close="closeDetails" />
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
    <GTConfirmDialog
      v-model:open="confirmingBulk"
      :title="t('Delete {n} files?', { n: several.length })"
      :message="t('They move to the bin, where they can be restored. A file in use is not deleted.')"
      :confirm-label="t('Delete')"
      :cancel-label="t('Cancel')"
      destructive
      @confirm="deleteSeveral"
    />
    <GTModal :open="!!duplicate" :title="t('Already in Media')" @update:open="(v: boolean) => !v && duplicates.shift()">
      <div v-if="duplicate" class="ml__dup">
        <img v-if="duplicatePicture(duplicate.asset)" :src="duplicatePicture(duplicate.asset)" :alt="duplicate.asset.alt" />
        <p>{{ t('{name} has the same content as {existing}, which is in Media already.', { name: duplicate.upload.file.name, existing: duplicate.asset.filename }) }}</p>
      </div>
      <template #footer>
        <GTButton variant="outlined" @click="uploadAnyway">{{ t('Upload anyway') }}</GTButton>
        <GTButton variant="primary" @click="takeExisting">{{ t('Use the existing file') }}</GTButton>
      </template>
    </GTModal>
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
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
}
.ml__bar > :first-child {
  flex: 1;
  min-width: 180px;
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
.ml__takes {
  margin: 0;
  font-size: 13px;
}
/* The bar belongs to the files, not to the whole window. */
.ml__bulk {
  position: sticky;
}
@media (max-width: 600px) {
  .ml__bulk :deep(.gt-bulk-action-bar__inner),
  .ml__bulk :deep(.gt-bulk-action-bar__actions) {
    flex-wrap: wrap;
  }
  .ml__bulk :deep(.gt-bulk-action-bar__actions) {
    order: 1;
    flex-basis: 100%;
  }
  .ml__bulk :deep(.gt-bulk-action-bar__clear) {
    margin-left: auto;
  }
}
.ml__next {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 12px;
  font-size: 13px;
}
.ml__dup {
  display: flex;
  gap: 16px;
  align-items: center;
}
.ml__dup img {
  width: 120px;
  height: 120px;
  object-fit: contain;
}
.ml__dup p {
  margin: 0;
  overflow-wrap: anywhere;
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
