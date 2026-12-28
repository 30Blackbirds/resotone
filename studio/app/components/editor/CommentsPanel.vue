<script setup lang="ts">
// Comments on the selected component (US-R124) with mentions, replies,
// resolving, editing and deleting (US-R128).
import { GTAlert, GTButton, GTCheckbox, GTConfirmDialog } from '@grundtone/vue'
import CommentBox from '~/components/editor/CommentBox.vue'
import CommentItem from '~/components/editor/CommentItem.vue'
import { useUndoToast } from '~/composables/useUndoToast'
import { resolvedCount, threads, type Thread } from '~/utils/editor/comments'
import { apiError, describe } from '~/utils/editor/errors'
import { atRest } from '~/utils/editor/focusField'
import type { Comment, CommentRights, Member } from '~/utils/editor/types'

const props = defineProps<{
  documentId: string
  componentKey: string
  componentName: (key: string) => string | undefined
  rights: CommentRights
  /** The comment to show, when the page was opened for one. */
  show?: { id: string }
  /** The comment the page was sent back with. */
  sentBack?: string
}>()
const { t } = useT()
const { editor } = useResonans()
const undo = useUndoToast()

const root = useTemplateRef<HTMLElement>('root')
const list = ref<Comment[]>([])
const members = ref<Member[]>([])
const replyTo = ref<string | null>(null)
const showResolved = ref(false)
const error = ref('')

async function load() {
  try {
    ;[list.value, members.value] = await Promise.all([editor.comments(props.documentId), editor.members().catch(() => [])])
  } catch {
    error.value = t('Could not load the comments')
    return
  }
  await reveal()
}
watch(() => props.documentId, load, { immediate: true })
watch(() => props.show, () => reveal())
watch(() => props.sentBack, (id) => { if (id && !list.value.some((c) => c.id === id)) void load() })

const shown = computed(() => threads(list.value, showResolved.value))
const resolved = computed(() => resolvedCount(list.value))
const target = computed(() => props.componentName(props.componentKey) ?? t('page'))

/** Scrolls to the comment the page was opened for, also in a resolved thread. */
async function reveal() {
  const id = props.show?.id
  if (!id || !list.value.some((c) => c.id === id)) return
  if (!shown.value.some((th) => [th.comment, ...th.replies].some((c) => c.id === id))) showResolved.value = true
  await nextTick()
  // The tab that Comments takes the place of may still be fading out above it.
  const el = await atRest(() => root.value?.querySelector<HTMLElement>(`[data-comment="${CSS.escape(id)}"]`))
  el?.scrollIntoView({ block: 'center' })
  el?.focus({ preventScroll: true })
}

/** Does something to the comments; says so, and answers false, when it fails. */
async function attempt(action: 'comment' | 'other', fn: () => Promise<void>): Promise<boolean> {
  error.value = ''
  try {
    await fn()
    return true
  } catch (e) {
    error.value = describe(t, action, apiError(e))
    return false
  }
}
const put = (c: Comment) => (list.value = list.value.map((x) => (x.id === c.id ? c : x)))

type Input = { text: string; mentions: string[] }
const add = (input: Input) =>
  attempt('comment', async () => { list.value = [...list.value, await editor.comment(props.documentId, { ...input, componentKey: props.componentKey })] })
const reply = (to: string) => (input: Input) =>
  attempt('comment', async () => {
    list.value = [...list.value, await editor.reply(to, input)]
    replyTo.value = null
  })
const save = (c: Comment) => (input: Input) => attempt('comment', async () => void put(await editor.editComment(c.id, input)))

const setResolved = (c: Comment, on: boolean) =>
  attempt('other', async () => {
    put(await editor.setResolved(c.id, on))
    if (on) undo.show(t('Comment resolved'), () => setResolved(c, false))
  })

const deleting = ref<Comment | null>(null)
const busy = ref(false)
const replies = (c: Comment | null) => list.value.some((x) => x.parentId && x.parentId === c?.id)
async function remove() {
  const c = deleting.value
  if (!c || busy.value) return
  busy.value = true
  // What is left of the thread is for the server to say.
  await attempt('other', async () => {
    await editor.deleteComment(c.id)
    list.value = await editor.comments(props.documentId)
  })
  busy.value = false
  deleting.value = null
  // The menu that asked may be gone with the comment.
  await nextTick()
  if (!root.value?.contains(document.activeElement)) root.value?.focus()
}

/** What a comment is about, as the page is now. */
const gone = (key: string) => !!key && !props.componentName(key)
const about = (c: Comment) => (c.parentId ? undefined : gone(c.componentKey) ? t('component deleted') : (props.componentName(c.componentKey) ?? t('page')))
const all = (th: Thread) => [th.comment, ...th.replies]
</script>

<template>
  <section ref="root" class="cm" :aria-label="t('Comments')" tabindex="-1">
    <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
    <p v-if="!shown.length" class="cm__empty">{{ t('No comments yet') }}</p>
    <ol class="cm__list">
      <li v-for="th in shown" :key="th.comment.id" class="cm__thread">
        <CommentItem
          v-for="c in all(th)" :key="c.id" :comment="c" :members="members" :about="about(c)" :gone="gone(c.componentKey)"
          :can-edit="rights.edit(c)" :can-delete="rights.delete(c)" :save="save(c)" @delete="deleting = c"
        />
        <div class="cm__actions">
          <GTButton variant="link" size="sm" @click="replyTo = replyTo === th.comment.id ? null : th.comment.id">{{ t('Reply') }}</GTButton>
          <GTButton v-if="rights.resolve(th.comment)" variant="link" size="sm" @click="setResolved(th.comment, !th.comment.resolvedAt)">
            {{ th.comment.resolvedAt ? t('Reopen') : t('Resolve') }}
          </GTButton>
        </div>
        <CommentBox v-if="replyTo === th.comment.id" class="cm__reply" :label="t('Reply')" :action="t('Reply')" :members="members" :rows="2" :send="reply(th.comment.id)" opened @cancel="replyTo = null" />
      </li>
    </ol>
    <GTCheckbox v-if="resolved" v-model="showResolved" :label="t('Show resolved ({n})', { n: resolved })" />

    <CommentBox :label="t('Comment on {target}', { target })" :action="t('Comment')" :members="members" :rows="3" :send="add" />

    <GTConfirmDialog
      :open="!!deleting" :title="t('Delete the comment?')"
      :message="replies(deleting) ? t('The text is deleted for good. The replies stay.') : t('It is deleted for good.')"
      :confirm-label="t('Delete')" :cancel-label="t('Cancel')" destructive :loading="busy"
      @confirm="remove" @update:open="(v: boolean) => { if (!v && !busy) deleting = null }"
    />
  </section>
</template>

<style scoped>
.cm { display: flex; flex-direction: column; gap: 12px; }
.cm:focus { outline: none; }
.cm__list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 12px; }
.cm__thread { border-bottom: 1px solid var(--rz-border); padding-bottom: 8px; }
.cm__actions { display: flex; gap: 8px; margin-left: 40px; }
.cm__reply { margin: 8px 0 0 32px; }
.cm__empty { color: var(--rz-text-muted); margin: 0; }
</style>
