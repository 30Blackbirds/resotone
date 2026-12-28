<script setup lang="ts">
// One comment or reply: who, what it is about, when, the text, and a menu with
// what the person may do to it (US-R124, US-R128).
import { GTAvatar, GTOverflowMenu, type OverflowMenuItem } from '@grundtone/vue'
import CommentBox from '~/components/editor/CommentBox.vue'
import CommentText from '~/components/editor/CommentText.vue'
import { initials } from '~/utils/editor/comments'
import type { Comment, Member } from '~/utils/editor/types'

const props = defineProps<{
  comment: Comment
  members: Member[]
  /** What it is about; not said of a reply. */
  about?: string
  /** What it is about is no longer on the page. */
  gone?: boolean
  canEdit: boolean
  canDelete: boolean
  save: (input: { text: string; mentions: string[] }) => Promise<boolean>
}>()
const emit = defineEmits<{ delete: [] }>()
const { t, ago } = useT()

const editing = ref(false)
const name = computed(() => props.comment.authorName || t('Someone'))
const items = computed<OverflowMenuItem[]>(() => [
  ...(props.canEdit ? [{ value: 'edit', label: t('Edit'), icon: 'pencil' }] : []),
  ...(props.canDelete ? [{ value: 'delete', label: t('Delete'), icon: 'trash', danger: true }] : []),
])
function choose(item: OverflowMenuItem) {
  if (item.value === 'edit') editing.value = true
  else emit('delete')
}
async function save(input: { text: string; mentions: string[] }) {
  const saved = await props.save(input)
  if (saved) editing.value = false
  return saved
}
</script>

<template>
  <article class="ci" :class="{ 'ci--reply': !!comment.parentId }" :data-comment="comment.id" tabindex="-1">
    <p v-if="comment.deletedAt" class="ci__deleted">{{ t('Comment deleted') }}</p>
    <template v-else>
      <GTAvatar :initials="initials(comment.authorName)" :name="name" size="sm" />
      <div class="ci__main">
        <p class="ci__meta">
          <strong>{{ name }}</strong>
          <span v-if="about"> · <component :is="gone ? 'em' : 'span'">{{ about }}</component></span>
          · <time :datetime="comment.createdAt">{{ ago(comment.createdAt) }}</time>
          <span v-if="comment.editedAt"> · {{ t('edited') }}</span>
        </p>
        <CommentBox v-if="editing" :label="t('Edit comment')" :action="t('Save')" :members="members" :rows="3" :comment="comment" :send="save" opened @cancel="editing = false" />
        <CommentText v-else :comment="comment" />
      </div>
      <GTOverflowMenu v-if="items.length && !editing" class="ci__menu" :items="items" align="right" :aria-label="t('Actions for the comment by {name}', { name })" @select="choose" />
    </template>
  </article>
</template>

<style scoped>
.ci { display: flex; gap: 8px; }
.ci--reply { margin-left: 32px; margin-top: 8px; }
.ci__main { flex: 1; min-width: 0; }
.ci__meta { margin: 0; font-size: 13px; color: var(--rz-text-muted); }
.ci__deleted { margin: 0; font-style: italic; color: var(--rz-text-muted); }
.ci__menu { flex: none; align-self: flex-start; }
</style>
