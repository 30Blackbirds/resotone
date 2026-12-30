<script setup lang="ts">
// One file's details (US-R281–R291): name, alt text, copyright, tags, focus
// point, folder, address, where it is used, and replace, download, delete. A
// Viewer reads all of it and may download; every change is for those who may
// edit. There is no Save: a text is saved when the person leaves it.
import { GTAlert, GTButton, GTCheckbox, GTCopyButton, GTIconButton, GTSelect } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import MediaDetailField from '~/components/media/MediaDetailField.vue'
import { copyTexts } from '~/utils/grundtoneTexts'
import {
  altLanguages,
  type DetailKey,
  detailPatch,
  detailText,
  needsAlt,
  problemOf,
  type AssetPatch,
  type Focus,
  type MediaAsset,
  type MediaFolder,
  type MediaProblem,
  type MediaUse,
  languageName,
  sizeLine,
} from '~/utils/media'

const props = defineProps<{ asset: MediaAsset; folders: MediaFolder[]; canEdit: boolean; canPurge?: boolean }>()
const emit = defineEmits<{ changed: [MediaAsset]; removed: [MediaAsset]; close: [] }>()
const { t, locale } = useT()
const api = useResonans()

const busy = ref(false)
// Why the last action was refused, and which file that was about: the answer
// may come after another file is opened.
const refused = ref<{ id: string; problem: MediaProblem } | null>(null)
const problem = computed(() => (refused.value?.id === props.asset.id ? refused.value.problem : null))
// A file takes the project's tags; an admin creates them under Lists and tags.
const problemText = computed(() =>
  problem.value?.code === 'unknown_tag'
    ? t('The project has no tag {tag}. An administrator creates tags under Lists and tags.', {
        tag: problem.value.tags?.join(', ') ?? '',
      })
    : problem.value?.message ?? '',
)

/** Changes to a file go one at a time, so each answer is newer than the last. */
let queue: Promise<unknown> = Promise.resolve()
function change(id: string, fn: () => Promise<MediaAsset>): Promise<boolean> {
  const done = queue.then(async () => {
    refused.value = null
    try {
      emit('changed', await fn())
      return true
    } catch (e) {
      refused.value = { id, problem: problemOf(t, e) }
      return false
    }
  })
  queue = done
  return done
}
async function run(fn: () => Promise<MediaAsset>) {
  busy.value = true
  await change(props.asset.id, fn)
  busy.value = false
}

// ---- texts ----
/** What is typed and not saved yet, by field; every other field shows the file. */
const typed = reactive(new Map<DetailKey, string>())
/** What is on its way to the server, so leaving twice saves once. */
const sending = new Map<string, string>()
const saved = ref<DetailKey | null>(null)
const textOf = (key: DetailKey) => typed.get(key) ?? detailText(props.asset, key)
function type(key: DetailKey, text: string) {
  typed.set(key, text)
  saved.value = null
}
async function save(key: DetailKey, asset = props.asset) {
  const text = typed.get(key)
  const sent = `${asset.id} ${key}`
  if (text === undefined || sending.get(sent) === text) return
  const patch = detailPatch(asset, key, text)
  if (!patch) {
    typed.delete(key)
    return
  }
  sending.set(sent, text)
  const ok = await change(asset.id, () => api.patchAsset(asset.id, patch))
  if (sending.get(sent) === text) sending.delete(sent)
  // A failed save keeps the text on screen; so does one typed on since.
  if (!ok || props.asset.id !== asset.id || typed.get(key) !== text) return
  typed.delete(key)
  saved.value = key
}
const saveAll = (asset = props.asset) => Promise.all([...typed.keys()].map((key) => save(key, asset)))
onBeforeUnmount(() => void saveAll())
/** Resolves when every change made here has been answered. */
defineExpose({ settled: () => queue })

// The alt text has a language: the installation's main one, whose text the
// others fall back to, and the project's own.
const { info, load: loadInfo } = useInstallation()
const projectLocales = ref<string[]>([])
onMounted(() => {
  void loadInfo()
  api.languages().then((l) => (projectLocales.value = l.locales), () => {}) // the main language is there without them
})
const altFields = computed(() => {
  const main = info.value?.defaultLocale ?? ''
  // Until the main language is known, only its own text can be named.
  const languages = main ? altLanguages(main, projectLocales.value, props.asset) : [main]
  return languages.map((tag) => ({
    key: (tag === main ? 'alt' : `alt:${tag}`) as DetailKey,
    label: languages.length > 1 ? t('Alt text ({language})', { language: languageName(tag, locale.value) }) : t('Alt text'),
    // The text a site gets for this language while it has none of its own.
    placeholder: tag === main ? undefined : textOf('alt'),
  }))
})
const patchNow = (patch: AssetPatch) => run(() => api.patchAsset(props.asset.id, patch))
const setDecorative = (decorative: boolean) => patchNow({ decorative })
const setFocus = (focus: Focus | null) => patchNow({ focus })
const move = (folder: string) => patchNow({ folderId: folder || null })

// ---- where it is used ----
const uses = ref<MediaUse[] | null>(null)
const usesFailed = ref(false)
const USES_SHOWN = 5
const allUses = ref(false)
const usesShown = computed(() => (allUses.value ? uses.value : uses.value?.slice(0, USES_SHOWN)) ?? [])
const moreUses = computed(() => (uses.value?.length ?? 0) - usesShown.value.length)

async function loadUses() {
  uses.value = null
  usesFailed.value = false
  const { id } = props.asset
  try {
    const found = await api.assetUsage(id)
    if (props.asset.id === id) uses.value = found
  } catch {
    if (props.asset.id === id) usesFailed.value = true
  }
}
watch(
  () => props.asset,
  (now, before) => {
    if (now.id === before?.id) return
    // What was typed and saved was the other file.
    if (before) void saveAll(before)
    typed.clear()
    saved.value = null
    allUses.value = false
    void loadUses()
  },
  { immediate: true },
)

const replaceInput = ref<HTMLInputElement | null>(null)
const progress = ref<number | null>(null)
async function onReplace(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  if (!file) return
  progress.value = 0
  await run(() => api.replaceAsset(props.asset.id, file, (f) => (progress.value = f)))
  progress.value = null
  if (replaceInput.value) replaceInput.value.value = ''
}

// Takes the file out of the view: into the bin, or out of it for good.
async function takeOut(fn: () => Promise<MediaAsset>) {
  busy.value = true
  refused.value = null
  const { id } = props.asset
  try {
    await queue
    emit('removed', await fn())
  } catch (e) {
    refused.value = { id, problem: problemOf(t, e) }
    if (problem.value?.uses) uses.value = problem.value.uses
  } finally {
    busy.value = false
  }
}
const confirming = ref(false)
function remove() {
  confirming.value = false
  return takeOut(() => api.deleteAsset(props.asset.id))
}
const confirmingPurge = ref(false)
function purge() {
  confirmingPurge.value = false
  const { asset } = props
  return takeOut(async () => {
    await api.purgeAsset(asset.id)
    return asset
  })
}
const restore = () => run(() => api.restoreAsset(props.asset.id))

const folderOptions = computed(() => [
  { value: '', label: t('No folder') },
  ...props.folders.map((f) => ({ value: f.id, label: f.name })),
])
const picture = useAssetPictures(() => [props.asset])
// The address sites get the file at, whole, so it can be pasted anywhere.
const address = computed(() => new URL(props.asset.url, info.value?.publicUrl || window.location.origin).href)
const addressTexts = computed(() => {
  const { copiedText, failedText } = copyTexts(t)
  return { copyText: t('Copy address'), copiedText, failedText }
})
const isImage = computed(() => props.asset.kind === 'image')
const inBin = computed(() => !!props.asset.deletedAt)
const editable = computed(() => props.canEdit && !inBin.value)
</script>

<template>
  <aside class="md" :aria-label="t('File details')">
    <header class="md__head">
      <h2 class="md__title" :title="asset.filename">{{ asset.filename }}</h2>
      <GTIconButton icon="close" variant="unstyled" size="lg" class="md__close" :label="t('Close details')" @click="emit('close')" />
    </header>

    <MediaFocusPoint
      v-if="picture(asset)"
      :src="picture(asset)!"
      :alt="asset.alt"
      :model-value="asset.focus"
      :disabled="!editable || busy"
      @update:model-value="setFocus"
    />
    <p class="md__facts">
      {{ asset.mime }} · {{ sizeLine(t, asset, locale) }}
    </p>

    <GTAlert v-if="inBin" variant="warning">{{ t('This file is in the bin.') }}</GTAlert>
    <GTAlert v-else-if="needsAlt(asset)" variant="info">{{ t('This image has no alt text yet.') }}</GTAlert>
    <GTAlert v-if="asset.variantsFailed" variant="warning">
      {{ t('Smaller versions of this image could not be made. Sites get the original instead. Replace the file to try again.') }}
    </GTAlert>

    <div class="md__form">
      <MediaDetailField
        :label="t('Name')"
        :model-value="textOf('filename')"
        :max="200"
        :readonly="!editable"
        :saved="saved === 'filename'"
        @update:model-value="type('filename', $event)"
        @leave="save('filename')"
      />
      <template v-if="isImage">
        <template v-if="!asset.decorative">
          <MediaDetailField
            v-for="(f, i) in altFields"
            :key="f.key"
            area
            :label="f.label"
            :help-text="i === 0 ? t('Describes the image for people who cannot see it. Used wherever the image appears.') : undefined"
            :placeholder="f.placeholder"
            :model-value="textOf(f.key)"
            :max="1000"
            :readonly="!editable"
            :saved="saved === f.key"
            @update:model-value="type(f.key, $event)"
            @leave="save(f.key)"
          />
          <p v-if="altFields.length > 1" class="md__muted">{{ t('A language without its own text gets the one in the main language.') }}</p>
        </template>
        <GTCheckbox
          :model-value="asset.decorative"
          :label="t('No alt text needed')"
          :help-text="t('For an image that is only decoration. Screen readers skip it.')"
          :disabled="!editable || busy"
          @update:model-value="setDecorative"
        />
      </template>
      <MediaDetailField
        :label="t('Copyright')"
        :model-value="textOf('copyright')"
        :max="300"
        :readonly="!editable"
        :saved="saved === 'copyright'"
        @update:model-value="type('copyright', $event)"
        @leave="save('copyright')"
      />
      <MediaDetailField
        :label="t('Tags')"
        :help-text="t('Separate tags with commas. Saved in lower case, with - for spaces.')"
        :model-value="textOf('tags')"
        :readonly="!editable"
        :saved="saved === 'tags'"
        @update:model-value="type('tags', $event)"
        @leave="save('tags')"
      />
      <GTSelect
        placeholder=""
        :label="t('Folder')"
        :model-value="asset.folderId ?? ''"
        :options="folderOptions"
        :disabled="!editable || busy"
        @update:model-value="move"
      />
    </div>

    <GTAlert v-if="problem" variant="error" role="alert">
      {{ problemText }}
      <GTButton v-if="typed.size" type="button" variant="link" size="sm" @click="saveAll()">{{ t('Try again') }}</GTButton>
    </GTAlert>

    <section class="md__uses">
      <h3 class="md__h3">{{ t('Used in') }}</h3>
      <p v-if="usesFailed" class="md__muted">
        {{ t('Could not read where the file is used.') }}
        <GTButton type="button" variant="link" size="sm" @click="loadUses">{{ t('Try again') }}</GTButton>
      </p>
      <p v-else-if="uses === null" class="md__muted">{{ t('Fetching…') }}</p>
      <p v-else-if="!uses.length" class="md__muted">{{ t('Not used anywhere.') }}</p>
      <ul v-else>
        <li v-for="u in usesShown" :key="u.documentId">
          <NuxtLink :to="`/${u.type}/${u.documentId}`">{{ u.title || u.slug }}</NuxtLink>
          <span class="md__muted"> · {{ u.type }} · {{ u.fields.join(', ') }}</span>
          <span v-if="u.deleted" class="md__muted"> · {{ t('in the bin') }}</span>
        </li>
      </ul>
      <GTButton v-if="moreUses > 0" type="button" variant="link" size="sm" @click="allUses = true">{{ t('and {n} more', { n: moreUses }) }}</GTButton>
    </section>

    <div class="md__row md__actions">
      <GTButton :as="'a'" :href="api.assetDownloadUrl(asset.id)" variant="secondary">{{ t('Download') }}</GTButton>
      <GTCopyButton v-if="!inBin" :value="address" variant="secondary" v-bind="addressTexts" />
      <template v-if="editable">
        <GTButton type="button" variant="secondary" :disabled="busy" @click="replaceInput?.click()">
          {{ progress !== null ? t('Replacing… {n}%', { n: Math.round(progress * 100) }) : t('Replace file') }}
        </GTButton>
        <input ref="replaceInput" type="file" hidden @change="onReplace" />
        <GTButton type="button" variant="negative" :disabled="busy || !!uses?.length" @click="confirming = true">
          {{ t('Delete') }}
        </GTButton>
      </template>
      <template v-else-if="inBin">
        <GTButton v-if="canEdit" type="button" variant="secondary" :loading="busy" @click="restore">
          {{ t('Restore') }}
        </GTButton>
        <GTButton v-if="canPurge" type="button" variant="negative" :disabled="busy" @click="confirmingPurge = true">
          {{ t('Delete permanently') }}
        </GTButton>
      </template>
    </div>
    <p v-if="editable && uses?.length" class="md__muted">{{ t('A file that is used cannot be deleted. Remove it where it is used first.') }}</p>

    <ConfirmDialog
      action="delete_file"
      v-model:open="confirming"
      :title="t('Delete this file?')"
      :message="t('It moves to the bin, where it can be restored.')"
      :confirm-label="t('Delete')"
      :cancel-label="t('Cancel')"
      destructive
      @confirm="remove"
    />
    <ConfirmDialog
      action="delete_file_for_good"
      v-model:open="confirmingPurge"
      :title="t('Delete {name} permanently?', { name: asset.filename })"
      :message="t('The file and its stored copies are removed for good. This cannot be undone.')"
      :confirm-label="t('Delete permanently')"
      :cancel-label="t('Cancel')"
      destructive
      @confirm="purge"
    />
  </aside>
</template>

<style scoped>
.md {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.md__head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 8px;
}
.md__title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.md__head :deep(.md__close) {
  color: var(--rz-text-muted, #5c636a);
}
.md__facts,
.md__muted {
  margin: 0;
  font-size: 12px;
  color: var(--rz-text-muted, #5c636a);
}
.md__form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.md__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.md__h3 {
  margin: 0 0 4px;
  font-size: 13px;
}
.md__uses ul {
  margin: 0;
  padding-left: 18px;
  font-size: 13px;
}
</style>
