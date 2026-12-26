<script setup lang="ts">
// Comments on the selected component (US-R124) with mentions, replies and
// resolving (US-R128). Comments are plain text: shown with {{ }}, never v-html.
import { GTAlert, GTAvatar, GTButton, GTCheckbox, GTTextarea } from '@grundtone/vue'
import { counterTexts } from '~/utils/grundtoneTexts'
import {
  componentKeys, componentLabel, initials, insertMention, mentionedIds, mentionQuery, relativeTime,
  resolvedCount, suggestMembers, threads,
} from '~/utils/editor/comments'
import { apiError, describe } from '~/utils/editor/errors'
import type { Comment, Member } from '~/utils/editor/types'

const props = defineProps<{ documentId: string; componentKey: string; body: Record<string, unknown>; canResolve: (c: Comment) => boolean }>()
const { t, date } = useT()
const { editor } = useResonans()

const list = ref<Comment[]>([])
const members = ref<Member[]>([])
const text = ref('')
const replyTo = ref<string | null>(null)
const replyText = ref('')
const showResolved = ref(false)
const sending = ref(false)
const error = ref('')

async function load() {
  try {
    ;[list.value, members.value] = await Promise.all([editor.comments(props.documentId), editor.members().catch(() => [])])
  } catch {
    error.value = t('Could not load the comments')
  }
}
watch(() => props.documentId, load, { immediate: true })

const keys = computed(() => componentKeys(props.body))
const shown = computed(() => threads(list.value, showResolved.value))
const resolved = computed(() => resolvedCount(list.value))
const query = computed(() => mentionQuery(text.value))
const suggestions = computed(() => (query.value === null ? [] : suggestMembers(query.value, members.value)))
const target = computed(() => props.componentKey || t('page'))

async function send(parent?: string) {
  const body = parent ? replyText.value : text.value
  if (!body.trim() || sending.value) return
  sending.value = true
  error.value = ''
  try {
    const input = { text: body, mentions: mentionedIds(body, members.value) }
    const c = parent ? await editor.reply(parent, input) : await editor.comment(props.documentId, { ...input, componentKey: props.componentKey })
    list.value = [...list.value, c]
    if (parent) {
      replyText.value = ''
      replyTo.value = null
    } else text.value = ''
  } catch (e) {
    // The text stays in the box.
    error.value = describe(t, 'comment', apiError(e))
  } finally {
    sending.value = false
  }
}

async function setResolved(c: Comment, resolved: boolean) {
  try {
    const next = await editor.setResolved(c.id, resolved)
    list.value = list.value.map((x) => (x.id === next.id ? next : x))
  } catch (e) {
    error.value = describe(t, 'other', apiError(e))
  }
}

const label = (key: string) => componentLabel(key, keys.value)
const when = (iso: string) => relativeTime(t, date, iso)
</script>

<template>
  <section class="cm" :aria-label="t('Comments')">
    <GTAlert v-if="error" variant="error">{{ error }}</GTAlert>
    <p v-if="!shown.length" class="cm__empty">{{ t('No comments yet') }}</p>
    <ol class="cm__list">
      <li v-for="th in shown" :key="th.comment.id" class="cm__thread">
        <article v-for="c in [th.comment, ...th.replies]" :key="c.id" class="cm__item" :class="{ 'cm__item--reply': !!c.parentId }">
          <GTAvatar :initials="initials(c.authorName)" :name="c.authorName || t('Someone')" size="sm" />
          <div>
            <p class="cm__meta">
              <strong>{{ c.authorName || t('Someone') }}</strong>
              <span v-if="!c.parentId"> · {{ c.componentKey ? label(c.componentKey).label : t('page') }}<em v-if="label(c.componentKey).deleted"> ({{ t('component deleted') }})</em></span>
              · <time :datetime="c.createdAt">{{ when(c.createdAt) }}</time>
            </p>
            <p class="cm__text">{{ c.text }}</p>
          </div>
        </article>
        <div class="cm__actions">
          <GTButton variant="link" size="sm" @click="replyTo = replyTo === th.comment.id ? null : th.comment.id">{{ t('Reply') }}</GTButton>
          <GTButton v-if="canResolve(th.comment)" variant="link" size="sm" @click="setResolved(th.comment, !th.comment.resolvedAt)">
            {{ th.comment.resolvedAt ? t('Reopen') : t('Resolve') }}
          </GTButton>
        </div>
        <form v-if="replyTo === th.comment.id" class="cm__form" @submit.prevent="send(th.comment.id)">
          <GTTextarea v-model="replyText" :label="t('Reply')" :rows="2" :max-chars="5000" v-bind="counterTexts(t)" block />
          <GTButton type="submit" size="sm" :disabled="!replyText.trim()" :loading="sending">{{ t('Reply') }}</GTButton>
        </form>
      </li>
    </ol>
    <GTCheckbox v-if="resolved" v-model="showResolved" :label="t('Show resolved ({n})', { n: resolved })" />

    <form class="cm__form" @submit.prevent="send()">
      <GTTextarea v-model="text" :label="t('Comment on {target}', { target })" :rows="3" :max-chars="5000" v-bind="counterTexts(t)" block />
      <ul v-if="suggestions.length" class="cm__suggest" :aria-label="t('People you can mention')">
        <li v-for="m in suggestions" :key="m.id">
          <GTButton variant="unstyled" size="sm" @click="text = insertMention(text, m)">{{ m.name }}</GTButton>
        </li>
      </ul>
      <GTButton type="submit" :disabled="!text.trim()" :loading="sending">{{ t('Comment') }}</GTButton>
    </form>
  </section>
</template>

<style scoped>
.cm { display: flex; flex-direction: column; gap: 12px; }
.cm__list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 12px; }
.cm__thread { border-bottom: 1px solid var(--rz-border); padding-bottom: 8px; }
.cm__item { display: flex; gap: 8px; }
.cm__item--reply { margin-left: 32px; margin-top: 8px; }
.cm__meta { margin: 0; font-size: 13px; color: var(--rz-text-muted); }
.cm__text { margin: 2px 0 0; white-space: pre-wrap; overflow-wrap: anywhere; }
.cm__actions { display: flex; gap: 8px; margin-left: 40px; }
.cm__form { display: flex; flex-direction: column; gap: 8px; align-items: flex-start; }
.cm__suggest { list-style: none; margin: 0; padding: 0; border: 1px solid var(--rz-border); border-radius: 8px; }
.cm__empty { color: var(--rz-text-muted); margin: 0; }
</style>
