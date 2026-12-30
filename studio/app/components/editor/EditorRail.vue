<script setup lang="ts">
// The right side (design: Edit, Info, Comments, History, JSON). What the page
// edits with is in the slot `edit`.
import { GTTabPanel, GTTabs } from '@grundtone/vue'
import type { CommentRights, EditorDocument, Member } from '~/utils/editor/types'

const props = defineProps<{
  doc: EditorDocument
  title: string
  slug: string
  componentKey: string
  locale: string
  canEdit: boolean
  canPublish: boolean
  /** A Reviewer reads and answers: no editing, and no JSON. */
  reviewer?: boolean
  busy: boolean
  slugLocked: boolean
  slugError: string
  /** The component with this key; none when it is no longer on the page. */
  componentName: (key: string) => string | undefined
  members: Member[]
  commentRights: CommentRights
  /** The comment the page was opened for. */
  showComment?: { id: string }
  /** The version the page is compared with now. */
  compared?: number
}>()
const emit = defineEmits<{ 'update:title': [v: string]; 'update:slug': [v: string]; tags: [tags: string[]]; restore: [version: number]; compare: [version: number] }>()
const { t } = useT()
const tab = defineModel<string>('tab', { default: 'edit' })
const tabs = computed(() => [
  { id: 'edit', label: props.reviewer ? t('Content') : t('Edit') },
  { id: 'info', label: t('Info') },
  { id: 'comments', label: t('Comments') },
  { id: 'history', label: t('History') },
  ...(props.reviewer ? [] : [{ id: 'json', label: t('JSON') }]),
])
</script>

<template>
  <aside class="er" :aria-label="t('Page details')">
    <GTTabs v-model="tab" :tabs="tabs" :aria-label="t('Page details')">
      <GTTabPanel id="edit"><slot name="edit" /></GTTabPanel>
      <GTTabPanel id="info">
        <EditorInfoPanel
          :doc="doc" :title="title" :slug="slug" :can-edit="canEdit" :can-publish="canPublish" :busy="busy" :slug-locked="slugLocked" :slug-error="slugError"
          @update:title="(v: string) => emit('update:title', v)" @update:slug="(v: string) => emit('update:slug', v)" @tags="(v: string[]) => emit('tags', v)"
        />
      </GTTabPanel>
      <GTTabPanel id="comments">
        <EditorCommentsPanel v-if="tab === 'comments'" :document-id="doc.id" :component-key="componentKey" :component-name="componentName" :rights="commentRights" :show="showComment" :sent-back="doc.review?.commentId" />
      </GTTabPanel>
      <GTTabPanel id="history">
        <EditorHistoryPanel v-if="tab === 'history'" :document-id="doc.id" :version="doc.version" :status="doc.status" :can-edit="canEdit" :members="members" comparable :compared="compared" @restore="(v: number) => emit('restore', v)" @compare="(v: number) => emit('compare', v)" />
      </GTTabPanel>
      <GTTabPanel v-if="!reviewer" id="json">
        <EditorJsonPanel v-if="tab === 'json'" :document-id="doc.id" :slug="doc.slug" :locale="locale" :version="doc.version" />
      </GTTabPanel>
    </GTTabs>
  </aside>
</template>

<style scoped>
.er { width: 376px; flex: none; border-left: 1px solid var(--rz-border); padding: 0 12px; overflow-y: auto; }
</style>
