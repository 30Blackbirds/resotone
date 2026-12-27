<script setup lang="ts">
// Info (US-R123, US-R138): title, slug and id. The slug change goes live with
// the next publish, which this says while it is pending. The tags are live at
// once (US-R127).
import { GTButton, GTInput, GTSummaryItem, GTSummaryList } from '@grundtone/vue'
import TagsField from '~/components/editor/TagsField.vue'
import type { EditorDocument } from '~/utils/editor/types'

const props = defineProps<{ doc: EditorDocument; title: string; slug: string; canEdit: boolean; canPublish: boolean; busy?: boolean; slugLocked: boolean; /** Why the slug was refused. */ slugError?: string }>()
const emit = defineEmits<{ 'update:title': [v: string]; 'update:slug': [v: string]; tags: [tags: string[]] }>()
const { t } = useT()
const copied = ref(false)

async function copyId() {
  await navigator.clipboard?.writeText(props.doc.id)
  copied.value = true
  setTimeout(() => (copied.value = false), 1500)
}
</script>

<template>
  <section class="ip" :aria-label="t('Info')">
    <GTInput :model-value="title" :label="t('Title')" :disabled="!canEdit" data-meta="title" block @update:model-value="(v: string) => emit('update:title', v)" />
    <GTInput
      :model-value="slug"
      :label="t('Slug')"
      :disabled="!canEdit || slugLocked"
      :help-text="doc.liveSlug ? t('Visitors use {slug} until you publish', { slug: doc.liveSlug }) : t('Lowercase letters, digits and hyphens')"
      :error-text="slugError"
      data-meta="slug"
      block
      @update:model-value="(v: string) => emit('update:slug', v)"
    />
    <TagsField :tags="doc.tags" :can-edit="canEdit" :needs-publisher="doc.status !== 'draft' && !canPublish" :busy="busy" @change="(v: string[]) => emit('tags', v)" />
    <GTSummaryList variant="borderless">
      <GTSummaryItem :label="t('Status')"><EditorStatusLamp :status="doc.status" :schedule="doc.schedule" /></GTSummaryItem>
      <GTSummaryItem :label="t('Type')">{{ doc.type }}</GTSummaryItem>
      <GTSummaryItem :label="t('ID')">
        <code>{{ doc.id }}</code>
        <GTButton variant="link" size="sm" @click="copyId">{{ copied ? t('Copied') : t('Copy') }}</GTButton>
      </GTSummaryItem>
    </GTSummaryList>
  </section>
</template>

<style scoped>
.ip { display: flex; flex-direction: column; gap: 12px; }
</style>
