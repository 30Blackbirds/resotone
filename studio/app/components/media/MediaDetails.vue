<script setup lang="ts">
// One file's details (US-R283–R289): name, alt text, copyright, tags, focus
// point, folder, where it is used, and replace, download, delete. A Viewer
// reads all of it and may download; every change is for those who may edit.
import { GTAlert, GTButton, GTConfirmDialog, GTIcon, GTInput, GTSelect, GTTextarea } from '@grundtone/vue'
import { counterTexts } from '~/utils/grundtoneTexts'
import {
  diffDetails,
  needsAlt,
  parseTags,
  problemOf,
  type Focus,
  type MediaAsset,
  type MediaFolder,
  type MediaProblem,
  type MediaUse,
  sizeLine,
} from '~/utils/media'

const props = defineProps<{ asset: MediaAsset; folders: MediaFolder[]; canEdit: boolean; canPurge?: boolean }>()
const emit = defineEmits<{ changed: [MediaAsset]; removed: [MediaAsset]; close: [] }>()
const { t, locale } = useT()
const api = useResonans()

const form = reactive({ filename: '', alt: '', copyright: '', tags: '' })
function reset() {
  form.filename = props.asset.filename
  form.alt = props.asset.alt
  form.copyright = props.asset.copyright
  form.tags = props.asset.tags.join(', ')
}
watch(() => props.asset, reset, { immediate: true })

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
const saved = ref(false)
const uses = ref<MediaUse[] | null>(null)

async function loadUses() {
  uses.value = null
  const { id } = props.asset
  const found = await api.assetUsage(id).catch(() => [])
  if (props.asset.id === id) uses.value = found
}
watch(
  () => props.asset.id,
  () => {
    // What was saved was the other file.
    saved.value = false
    void loadUses()
  },
  { immediate: true },
)

const patch = computed(() => diffDetails(props.asset, { ...form, tags: parseTags(form.tags) }))
const dirty = computed(() => Object.keys(patch.value).length > 0)

async function run(fn: () => Promise<MediaAsset>) {
  busy.value = true
  refused.value = null
  saved.value = false
  const { id } = props.asset
  try {
    emit('changed', await fn())
    saved.value = props.asset.id === id
  } catch (e) {
    refused.value = { id, problem: problemOf(e) }
  } finally {
    busy.value = false
  }
}

const save = () => run(() => api.patchAsset(props.asset.id, patch.value))
const setFocus = (f: Focus | null) => run(() => api.patchAsset(props.asset.id, { focus: f }))
const move = (folder: string) => run(() => api.patchAsset(props.asset.id, { folderId: folder || null }))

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
    emit('removed', await fn())
  } catch (e) {
    refused.value = { id, problem: problemOf(e) }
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
const isImage = computed(() => props.asset.kind === 'image')
const inBin = computed(() => !!props.asset.deletedAt)
const editable = computed(() => props.canEdit && !inBin.value)
</script>

<template>
  <aside class="md" :aria-label="t('File details')">
    <header class="md__head">
      <h2 class="md__title" :title="asset.filename">{{ asset.filename }}</h2>
      <button type="button" class="md__close" :aria-label="t('Close details')" @click="emit('close')"><GTIcon name="close" size="md" /></button>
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
      {{ asset.mime }} · {{ sizeLine(asset, locale) }}
    </p>

    <GTAlert v-if="inBin" variant="warning">{{ t('This file is in the bin.') }}</GTAlert>
    <GTAlert v-else-if="needsAlt(asset)" variant="info">{{ t('This image has no alt text yet.') }}</GTAlert>

    <form class="md__form" @submit.prevent="save">
      <GTInput v-model="form.filename" :label="t('Name')" :readonly="!editable" :maxlength="200" block />
      <GTTextarea
        v-if="isImage"
        v-model="form.alt"
        :label="t('Alt text')"
        :help-text="t('Describes the image for people who cannot see it. Used wherever the image appears.')"
        :readonly="!editable"
        :max-chars="1000"
        v-bind="counterTexts(t)"
        :rows="3"
        block
      />
      <GTInput v-model="form.copyright" :label="t('Copyright')" :readonly="!editable" :maxlength="300" block />
      <GTInput
        v-model="form.tags"
        :label="t('Tags')"
        :help-text="t('Separate tags with commas. Saved in lower case, with - for spaces.')"
        :readonly="!editable"
        block
      />
      <GTSelect
        placeholder=""
        :label="t('Folder')"
        :model-value="asset.folderId ?? ''"
        :options="folderOptions"
        :disabled="!editable || busy"
        @update:model-value="move"
      />
      <div v-if="editable" class="md__row">
        <GTButton type="submit" variant="primary" :disabled="!dirty" :loading="busy">{{ t('Save') }}</GTButton>
        <GTButton v-if="dirty" type="button" variant="link" @click="reset">{{ t('Undo changes') }}</GTButton>
        <span v-if="saved && !dirty" class="md__ok" role="status">{{ t('Saved') }}</span>
      </div>
    </form>

    <GTAlert v-if="problem" variant="error" role="alert">{{ problemText }}</GTAlert>

    <section class="md__uses">
      <h3 class="md__h3">{{ t('Used in') }}</h3>
      <p v-if="uses === null" class="md__muted">{{ t('Fetching…') }}</p>
      <p v-else-if="!uses.length" class="md__muted">{{ t('Not used anywhere.') }}</p>
      <ul v-else>
        <li v-for="u in uses" :key="u.documentId">
          <NuxtLink :to="`/${u.type}/${u.documentId}`">{{ u.title || u.slug }}</NuxtLink>
          <span class="md__muted"> · {{ u.type }} · {{ u.fields.join(', ') }}</span>
          <span v-if="u.deleted" class="md__muted"> · {{ t('in the bin') }}</span>
        </li>
      </ul>
    </section>

    <div class="md__row md__actions">
      <GTButton :as="'a'" :href="api.assetDownloadUrl(asset.id)" variant="secondary">{{ t('Download') }}</GTButton>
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

    <GTConfirmDialog
      :close-label="t('Close')"
      v-model:open="confirming"
      :title="t('Delete this file?')"
      :message="t('It moves to the bin, where it can be restored.')"
      :confirm-label="t('Delete')"
      :cancel-label="t('Cancel')"
      destructive
      @confirm="remove"
    />
    <GTConfirmDialog
      :close-label="t('Close')"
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
.md__close {
  display: inline-flex;
  background: none;
  border: 0;
  cursor: pointer;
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
.md__ok {
  font-size: 12px;
  color: var(--rz-success-text);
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
