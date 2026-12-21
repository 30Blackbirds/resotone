<script setup lang="ts">
// The right rail (design: Info, Comments, History, JSON).
import { GTTabPanel, GTTabs } from '@grundtone/vue'
import type { Comment, EditorDocument, Member } from '~/utils/editor/types'

defineProps<{
  doc: EditorDocument
  title: string
  slug: string
  body: Record<string, unknown>
  componentKey: string
  locale: string
  canEdit: boolean
  slugLocked: boolean
  members: Member[]
  canResolve: (c: Comment) => boolean
}>()
const emit = defineEmits<{ 'update:title': [v: string]; 'update:slug': [v: string]; restore: [version: number] }>()
const { t } = useT()
const tab = ref('info')
const tabs = computed(() => [
  { id: 'info', label: t('Info') },
  { id: 'comments', label: t('Comments') },
  { id: 'history', label: t('History') },
  { id: 'json', label: t('JSON') },
])
</script>

<template>
  <aside class="er" :aria-label="t('Page details')">
    <GTTabs v-model="tab" :tabs="tabs" :aria-label="t('Page details')">
      <GTTabPanel id="info">
        <EditorInfoPanel
          :doc="doc" :title="title" :slug="slug" :can-edit="canEdit" :slug-locked="slugLocked"
          @update:title="(v: string) => emit('update:title', v)" @update:slug="(v: string) => emit('update:slug', v)"
        />
      </GTTabPanel>
      <GTTabPanel id="comments">
        <EditorCommentsPanel v-if="tab === 'comments'" :document-id="doc.id" :component-key="componentKey" :body="body" :can-resolve="canResolve" />
      </GTTabPanel>
      <GTTabPanel id="history">
        <EditorHistoryPanel v-if="tab === 'history'" :document-id="doc.id" :version="doc.version" :can-edit="canEdit" :members="members" @restore="(v: number) => emit('restore', v)" />
      </GTTabPanel>
      <GTTabPanel id="json">
        <EditorJsonPanel v-if="tab === 'json'" :document-id="doc.id" :slug="doc.slug" :locale="locale" :version="doc.version" />
      </GTTabPanel>
    </GTTabs>
  </aside>
</template>

<style scoped>
.er { width: 320px; flex: none; border-left: 1px solid var(--rz-border); padding: 0 12px; overflow-y: auto; }
</style>
