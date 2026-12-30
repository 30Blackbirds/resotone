<script setup lang="ts">
// Info (US-R123, US-R136): title, folder, slug, status and id. The folder's part of the
// address is shown and only the last part can be typed. A new address goes live
// with the next publish, which this says while it is pending. The tags are live at
// once (US-R127).
import { GTButton, GTInput, GTSummaryItem, GTSummaryList } from '@grundtone/vue'
import FolderField from '~/components/editor/FolderField.vue'
import TagsField from '~/components/editor/TagsField.vue'
import { usePageActions } from '~/composables/usePageActions'
import { splitSlug } from '~/utils/editor/folders'
import type { EditorDocument } from '~/utils/editor/types'

const props = defineProps<{ doc: EditorDocument; title: string; slug: string; canEdit: boolean; canPublish: boolean; busy?: boolean; slugLocked: boolean; /** Why the slug was refused. */ slugError?: string }>()
const emit = defineEmits<{ 'update:title': [v: string]; 'update:slug': [v: string]; tags: [tags: string[]] }>()
const { t } = useT()
const copied = ref(false)

const { move, why } = usePageActions()
const moving = ref(false)
const refused = ref('')
const within = computed(() => {
  const { folder } = splitSlug(props.doc.slug)
  return folder && `${folder}/`
})
const slugHelp = computed(() => {
  if (props.doc.liveSlug) return t('Visitors use {slug} until you publish', { slug: props.doc.liveSlug })
  return within.value ? t('In the folder {path}', { path: within.value }) : t('Lowercase letters, digits, underscores and hyphens')
})
async function moveTo(folder: string | null) {
  moving.value = true
  refused.value = ''
  try {
    await move(props.doc, folder)
  } catch (e) {
    refused.value = why(e)
  } finally {
    moving.value = false
  }
}

async function copyId() {
  await navigator.clipboard?.writeText(props.doc.id)
  copied.value = true
  setTimeout(() => (copied.value = false), 1500)
}
</script>

<template>
  <section class="ip" :aria-label="t('Info')">
    <GTInput :model-value="title" :label="t('Title')" :disabled="!canEdit" data-meta="title" block @update:model-value="(v: string) => emit('update:title', v)" />
    <FolderField
      v-if="!slugLocked"
      :model-value="doc.folderId ?? null" :label="t('Folder')" :disabled="!canEdit || busy || moving" :error-text="refused" data-meta="folder"
      @update:model-value="moveTo"
    />
    <GTInput
      :model-value="slug"
      :label="t('Slug')"
      :disabled="!canEdit || slugLocked"
      :prefix="within || undefined"
      :help-text="slugHelp"
      :error-text="slugError"
      data-meta="slug"
      block
      @update:model-value="(v: string) => emit('update:slug', v)"
    />
    <TagsField :tags="doc.tags" :can-edit="canEdit" :needs-publisher="doc.status !== 'draft' && !canPublish" :busy="busy" @change="(v: string[]) => emit('tags', v)" />
    <GTSummaryList variant="borderless">
      <GTSummaryItem :label="t('Status')"><EditorStatusLamp :status="doc.status" :schedule="doc.schedule" /></GTSummaryItem>
      <GTSummaryItem :label="t('Type')"><NuxtLink class="ip__type" :to="`/${doc.type}`">{{ doc.type }}</NuxtLink></GTSummaryItem>
      <GTSummaryItem :label="t('ID')">
        <code>{{ doc.id }}</code>
        <GTButton variant="link" size="sm" @click="copyId">{{ copied ? t('Copied') : t('Copy') }}</GTButton>
      </GTSummaryItem>
    </GTSummaryList>
  </section>
</template>

<style scoped>
.ip { display: flex; flex-direction: column; gap: 12px; }
.ip__type { text-decoration: underline; }
</style>
