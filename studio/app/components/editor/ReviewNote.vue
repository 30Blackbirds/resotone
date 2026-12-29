<script setup lang="ts">
// The note over a page in review: who sent it, sent it back or approved it, and
// what they wrote (US-R164 to US-R166).
import { GTAvatar, GTButton } from '@grundtone/vue'
import { initials, written } from '~/utils/editor/comments'
import { reviewNote } from '~/utils/editor/review'
import type { EditorDocument, Member } from '~/utils/editor/types'

const props = defineProps<{ doc: EditorDocument; canEdit: boolean; canPublish: boolean; members: Member[]; /** Whether what changed is on screen already. */ comparing?: boolean }>()
const emit = defineEmits<{ send: []; compare: [] }>()
const { t, ago } = useT()
const note = computed(() => reviewNote(t, props.doc, { edit: props.canEdit, publish: props.canPublish }))
/** A comment holds ids where it mentions someone. */
const message = computed(() => written(note.value?.message ?? '', (id) => props.members.find((m) => m.id === id)?.name || t('Someone')))
/** A page in review has something to compare with once it is published (US-R168). */
const canCompare = computed(() => !props.comparing && props.doc.review?.state === 'in_review' && props.doc.status !== 'draft')
</script>

<template>
  <section v-if="note" class="rn" :aria-label="t('Review')">
    <GTAvatar v-if="note.who" :initials="initials(note.who)" :name="note.who" size="sm" aria-hidden="true" />
    <div class="rn__text">
      <p><strong>{{ note.heading }}</strong> <span v-if="note.when" class="rn__when"><template v-if="note.by">{{ note.by }}, </template><time :datetime="note.when">{{ ago(note.when) }}</time></span></p>
      <p v-if="message" class="rn__message">{{ message }}</p>
      <p v-if="note.next">{{ note.next }}</p>
      <GTButton v-if="canCompare" variant="link" size="sm" @click="emit('compare')">{{ t('See what changed since it was published') }}</GTButton>
    </div>
    <GTButton v-if="note.again" variant="outlined" size="sm" @click="emit('send')">{{ t('Send for review') }}</GTButton>
  </section>
</template>

<style scoped>
.rn { display: flex; align-items: flex-start; gap: 12px; padding: 12px; border: 1px solid var(--rz-ink); border-radius: 8px; background: var(--rz-surface-2); }
.rn__text { flex: 1; min-width: 0; }
.rn__text p { margin: 0; }
.rn__when { color: var(--rz-text-muted); }
/* A long message scrolls here: the page under it stays in view. */
.rn__message { max-height: 96px; overflow-y: auto; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
