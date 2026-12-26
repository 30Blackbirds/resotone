<script setup lang="ts">
// Info (US-R123, US-R138): title, slug and id. The slug change goes live with
// the next publish, which this says while it is pending.
import { GTButton, GTInput, GTSummaryItem, GTSummaryList } from '@grundtone/vue'
import { lampFor } from '~/utils/editor/status'
import type { EditorDocument } from '~/utils/editor/types'

const props = defineProps<{ doc: EditorDocument; title: string; slug: string; canEdit: boolean; slugLocked: boolean }>()
const emit = defineEmits<{ 'update:title': [v: string]; 'update:slug': [v: string] }>()
const { t } = useT()
const copied = ref(false)

async function copyId() {
  await navigator.clipboard?.writeText(props.doc.id)
  copied.value = true
  setTimeout(() => (copied.value = false), 1500)
}
const lamp = computed(() => lampFor(t, props.doc.status, props.doc.schedule))
</script>

<template>
  <section class="ip" :aria-label="t('Info')">
    <GTInput :model-value="title" :label="t('Title')" :disabled="!canEdit" block @update:model-value="(v: string) => emit('update:title', v)" />
    <GTInput
      :model-value="slug"
      :label="t('Slug')"
      :disabled="!canEdit || slugLocked"
      :help-text="doc.liveSlug ? t('Visitors use {slug} until you publish', { slug: doc.liveSlug }) : t('Lowercase letters, digits and hyphens')"
      block
      @update:model-value="(v: string) => emit('update:slug', v)"
    />
    <GTSummaryList variant="borderless">
      <GTSummaryItem :label="t('Status')">{{ t(lamp.label) }}</GTSummaryItem>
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
