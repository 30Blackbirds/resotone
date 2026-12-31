<script setup lang="ts">
// The right side (design: Edit, Info, Comments, History, JSON): a rail of icons
// at the edge, and the open panel beside it, with its heading. What the page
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
  /** The time the page was opened for, from Activity. */
  showVersion?: { at: string }
  /** The version the page is compared with now. */
  compared?: number
}>()
const emit = defineEmits<{ 'update:title': [v: string]; 'update:slug': [v: string]; tags: [tags: string[]]; restore: [version: number]; compare: [version: number] }>()
const { t } = useT()
const tab = defineModel<string>('tab', { default: 'edit' })
const tabs = computed(() => [
  { id: 'edit', label: props.reviewer ? t('Content') : t('Edit'), icon: 'pencil' },
  { id: 'info', label: t('Info'), icon: 'info-circle' },
  { id: 'comments', label: t('Comments'), icon: 'message-square' },
  { id: 'history', label: t('History'), icon: 'history' },
  ...(props.reviewer ? [] : [{ id: 'json', label: t('JSON'), icon: 'braces' }]),
])
/** JSON has its heading beside its buttons, and a chosen component is its own. */
const heading = computed(() => {
  if (tab.value === 'json' || (tab.value === 'edit' && props.componentName(props.componentKey))) return ''
  return tabs.value.find((x) => x.id === tab.value)?.label ?? ''
})
</script>

<template>
  <aside class="er" :aria-label="t('Page details')">
    <GTTabs v-model="tab" class="er__tabs rz-rail-tabs" orientation="vertical" icon-only list-position="end" :tabs="tabs" :aria-label="t('Page details')">
      <h2 v-if="heading" class="er__title rz-panel-title">{{ heading }}</h2>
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
        <EditorHistoryPanel v-if="tab === 'history'" :document-id="doc.id" :version="doc.version" :status="doc.status" :can-edit="canEdit" :members="members" comparable :compared="compared" :shown="showVersion" @restore="(v: number) => emit('restore', v)" @compare="(v: number) => emit('compare', v)" />
      </GTTabPanel>
      <GTTabPanel v-if="!reviewer" id="json">
        <EditorJsonPanel v-if="tab === 'json'" :document-id="doc.id" :slug="doc.slug" :locale="locale" :version="doc.version" />
      </GTTabPanel>
    </GTTabs>
  </aside>
</template>

<style scoped>
.er { display: flex; width: 400px; min-height: 0; box-sizing: border-box; border-left: 1px solid var(--rz-ink); background: var(--rz-surface); }
.er__tabs { flex: 1; }
.er__title { margin-bottom: 8px; }
</style>
