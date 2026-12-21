<script setup lang="ts">
// The media library's body, for the shell's Media overlay to host (and for the
// /assets page until it does). Self-contained: it fetches through useResonans
// and owns no frame, menu or shortcut.
//
// mode 'browse' (US-R270–R289): folders, search, filters, upload, details.
// mode 'choose' (US-R290): the same library, where clicking files picks them
// and "Choose" emits them; useMediaOverlay settles the caller's promise.
import { GTAlert, GTButton, GTCheckbox, GTConfirmDialog, GTFileUpload, GTSearchField, GTTag } from '@grundtone/vue'
import {
  appendPage,
  checkUpload,
  focusPosition,
  formatBytes,
  KIND_FILTERS,
  kindOf,
  needsAlt,
  problemOf,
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
  }>(),
  { mode: 'browse', kind: '', multiple: false, startUpload: false, canEdit: true },
)
const emit = defineEmits<{ choose: [MediaAsset[]]; cancel: []; count: [number] }>()
const { t } = useT()
const api = useResonans()

const PAGE = 60
const folders = ref<MediaFolder[]>([])
const folder = ref<string | null>(null)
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
    if (mine !== seq) return // a newer search answered first
    assets.value = more ? appendPage(assets.value, page.assets) : page.assets
    total.value = page.total
    next.value = page.nextCursor
    rules.value = page.rules
    emit('count', page.total)
  } catch (e) {
    if (mine === seq) problem.value = problemOf(e)
  } finally {
    if (mine === seq) loading.value = false
  }
}

onMounted(() => {
  loadFolders()
  load()
})
watch([folder, kindFilter, unused, bin], () => load())
// TODO(grundtone): a debounce on GTSearchField or a useDebounce composable (requested).
let timer: ReturnType<typeof setTimeout> | undefined
watch(query, () => {
  clearTimeout(timer)
  timer = setTimeout(() => load(), 250)
})
onBeforeUnmount(() => clearTimeout(timer))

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
async function moveTo(target: string | null, id: string) {
  problem.value = null
  try {
    replaced(await api.patchAsset(id, { folderId: target }))
  } catch (e) {
    problem.value = problemOf(e)
  }
  await loadFolders()
  if (folder.value) await load()
}

// ---- upload ----
interface Upload {
  name: string
  progress: number
  state: 'sending' | 'done' | 'refused'
  message?: string
}
const uploads = ref<Upload[]>([])
const showUpload = ref(props.startUpload)

function refusal(file: File): string | null {
  const r = checkUpload(file, rules.value)
  if (!r) return null
  return r.reason === 'too_large'
    ? t('Larger than {max}, the limit for this project.', { max: formatBytes(r.maxBytes) })
    : t('This type of file is not allowed in this project.')
}

async function uploadFiles(files: File[]) {
  const uploaded: MediaAsset[] = []
  await Promise.all(
    files.map(async (file) => {
      const u = reactive<Upload>({ name: file.name, progress: 0, state: 'sending' })
      uploads.value.push(u)
      const early = refusal(file)
      if (early) {
        Object.assign(u, { state: 'refused', message: early })
        return
      }
      try {
        const a = await api.uploadAsset(file, folder.value, (f) => (u.progress = f))
        Object.assign(u, { state: 'done', progress: 1 })
        uploaded.push(a)
      } catch (e) {
        Object.assign(u, { state: 'refused', message: problemOf(e).message })
      }
    }),
  )
  if (!uploaded.length) return
  await Promise.all([load(), loadFolders()])
  // Ask for alt text right after upload (US-R275): open the first image without it.
  const first = uploaded.find(needsAlt)
  if (first && props.canEdit) open.value = first
  if (props.mode === 'choose' && !props.multiple && uploaded.length === 1) toggle(uploaded[0]!)
}
// The shell's "Upload media" (New menu, Go to) calls this from the person's own
// click, so the browser opens its file picker (US-R276).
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
const clearUploads = () => (uploads.value = uploads.value.filter((u) => u.state === 'sending'))

const dragging = ref(false)
function onDropFiles(e: DragEvent) {
  dragging.value = false
  const files = [...(e.dataTransfer?.files ?? [])]
  if (files.length && props.canEdit && !bin.value) uploadFiles(files)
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
function onTile(a: MediaAsset) {
  if (props.mode === 'choose') toggle(a)
  else open.value = a
}
const isPicked = (a: MediaAsset) => picked.value.some((p) => p.id === a.id)
function onDragTile(e: DragEvent, a: MediaAsset) {
  if (!props.canEdit || a.deletedAt) return
  e.dataTransfer?.setData('application/x-resotone-asset', a.id)
}

function replaced(a: MediaAsset) {
  assets.value = assets.value.map((x) => (x.id === a.id ? a : x))
  if (open.value?.id === a.id) open.value = a
  picked.value = picked.value.map((x) => (x.id === a.id ? a : x))
}
function removed(a: MediaAsset) {
  assets.value = assets.value.filter((x) => x.id !== a.id)
  total.value = Math.max(0, total.value - 1)
  open.value = null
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
  <!-- TODO(grundtone): GTDropZone around the library (requested); a local drop handler until then. -->
  <div class="ml" :class="{ 'ml--drop': dragging }" @dragover.prevent="dragging = canEdit && !bin" @dragleave.self="dragging = false" @drop.prevent="onDropFiles">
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
        <GTSearchField v-model="query" :label="t('Search media')" :placeholder="t('Search by name, alt text or tag')" />
        <GTButton v-if="canEdit && !bin" type="button" variant="primary" @click="showUpload = !showUpload">{{ t('Upload') }}</GTButton>
      </div>
      <div class="ml__filters" role="group" :aria-label="t('Show')">
        <GTTag
          v-for="k in KIND_FILTERS"
          :key="k"
          :label="kindLabel(k)"
          :value="k"
          :selected="kindFilter === k"
          :disabled="!!kind && k !== kind"
          size="sm"
          @click="kindFilter = k"
        />
        <GTTag :label="t('Unused')" :selected="unused" size="sm" @click="unused = !unused" />
        <span class="ml__total" role="status">{{ t('{n} files', { n: total }) }}</span>
      </div>

      <input ref="filePicker" type="file" multiple hidden @change="onPicked" />
      <div v-if="showUpload && canEdit && !bin" class="ml__upload">
        <GTFileUpload
          multiple
          :label="t('Add files')"
          :help-text="rules.maxBytes ? t('Up to {max} per file. You can also drop files on the library.', { max: formatBytes(rules.maxBytes) }) : ''"
          @change="uploadFiles"
        />
        <!-- TODO(grundtone): GTFileUpload has no per-file progress; this list stands in. -->
        <ul v-if="uploads.length" class="ml__uploads" aria-live="polite">
          <li v-for="(u, i) in uploads" :key="i" :class="`is-${u.state}`">
            <span class="ml__uname">{{ u.name }}</span>
            <progress v-if="u.state === 'sending'" :value="u.progress" max="1" :aria-label="t('Uploading {name}', { name: u.name })" />
            <span v-else-if="u.state === 'done'">{{ t('Uploaded') }}</span>
            <span v-else class="ml__err">{{ u.message }}</span>
          </li>
        </ul>
        <GTButton v-if="uploads.some((u) => u.state !== 'sending')" type="button" variant="link" @click="clearUploads">{{ t('Clear list') }}</GTButton>
      </div>

      <GTAlert v-if="problem" variant="error" role="alert">{{ problem.message }}</GTAlert>

      <p v-if="!loading && !assets.length" class="ml__empty">
        {{ query || kindFilter || unused ? t('No files match.') : bin ? t('The bin is empty.') : t('No files yet. Upload the first one.') }}
      </p>

      <!-- TODO(grundtone): GTMediaGrid / GTMediaTile when grundtone ships them. -->
      <ul class="ml__grid" :aria-busy="loading">
        <li v-for="a in assets" :key="a.id">
          <button
            type="button"
            class="ml__tile"
            :class="{ 'is-picked': isPicked(a), 'is-open': open?.id === a.id, 'is-off': mode === 'choose' && !choosable(a) }"
            :aria-pressed="mode === 'choose' ? isPicked(a) : undefined"
            :draggable="canEdit && !a.deletedAt"
            @click="onTile(a)"
            @dblclick="mode === 'choose' && choosable(a) && emit('choose', [a])"
            @dragstart="onDragTile($event, a)"
          >
            <span class="ml__thumb">
              <img v-if="a.kind === 'image'" :src="a.previewUrl || a.url" :alt="a.alt" loading="lazy" :style="{ objectPosition: focusPosition(a.focus) }" />
              <span v-else class="ml__ext" aria-hidden="true">{{ (a.filename.split('.').pop() || '').slice(0, 4).toUpperCase() }}</span>
              <span v-if="needsAlt(a) && !a.deletedAt" class="ml__flag">{{ t('No alt text') }}</span>
            </span>
            <span class="ml__name" :title="a.filename">{{ a.filename }}</span>
            <span class="ml__sub">{{ formatBytes(a.sizeBytes) }}<template v-if="a.width"> · {{ a.width }}×{{ a.height }}</template></span>
          </button>
        </li>
      </ul>
      <GTButton v-if="next" type="button" variant="secondary" :loading="loading" @click="load(true)">{{ t('Show more') }}</GTButton>

      <footer v-if="mode === 'choose'" class="ml__choose">
        <span>{{ t('{n} chosen', { n: picked.length }) }}</span>
        <GTButton type="button" variant="secondary" @click="emit('cancel')">{{ t('Cancel') }}</GTButton>
        <GTButton type="button" variant="primary" :disabled="!picked.length" @click="emit('choose', picked)">{{ t('Choose') }}</GTButton>
      </footer>
    </div>

    <div v-if="open" class="ml__details">
      <MediaDetails :asset="open" :folders="folders" :can-edit="canEdit" @changed="changed" @removed="removed" @close="open = null" />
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
  </div>
</template>

<style scoped>
.ml {
  display: grid;
  grid-template-columns: 200px minmax(0, 1fr) auto;
  gap: 20px;
  align-items: start;
}
.ml--drop {
  outline: 2px dashed var(--rz-primary, #dc3545);
  outline-offset: 6px;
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
.ml__uploads {
  list-style: none;
  margin: 8px 0 0;
  padding: 0;
  font-size: 13px;
}
.ml__uploads li {
  display: flex;
  gap: 10px;
  align-items: center;
  padding: 2px 0;
}
.ml__uname {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ml__err {
  color: var(--rz-danger, #dc3545);
}
.ml__empty {
  color: var(--rz-text-muted, #5c636a);
  font-size: 14px;
}
.ml__grid {
  list-style: none;
  margin: 0;
  padding: 0;
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: 12px;
}
.ml__tile {
  display: flex;
  flex-direction: column;
  width: 100%;
  padding: 0 0 8px;
  font: inherit;
  text-align: left;
  color: inherit;
  background: var(--rz-raised, #fff);
  border: 1px solid var(--rz-border, #dee2e6);
  border-radius: 10px;
  overflow: hidden;
  cursor: pointer;
}
.ml__tile.is-open,
.ml__tile.is-picked {
  border-color: var(--rz-primary, #dc3545);
  box-shadow: 0 0 0 1px var(--rz-primary, #dc3545);
}
.ml__tile.is-off {
  opacity: 0.45;
  cursor: not-allowed;
}
.ml__thumb {
  position: relative;
  height: 110px;
  overflow: hidden;
  display: grid;
  place-items: center;
  background: var(--rz-surface-2, #ece9e2);
}
.ml__thumb img {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.ml__ext {
  font-size: 13px;
  font-weight: 700;
  color: var(--rz-text-muted, #5c636a);
}
.ml__flag {
  position: absolute;
  left: 6px;
  bottom: 6px;
  font-size: 10px;
  padding: 1px 6px;
  border-radius: 4px;
  background: rgb(0 0 0 / 65%);
  color: #fff;
}
.ml__name {
  padding: 8px 10px 0;
  font-size: 12.5px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ml__sub {
  padding: 0 10px;
  font-size: 11px;
  color: var(--rz-text-muted, #5c636a);
}
.ml__choose {
  position: sticky;
  bottom: 0;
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
