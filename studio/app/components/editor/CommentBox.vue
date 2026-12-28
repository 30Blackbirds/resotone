<script setup lang="ts">
// The box a comment, a reply or an edit is written in (US-R124, US-R128). "@"
// offers the project's members; the text is sent with their ids in it.
import { GTAvatar, GTButton, GTTextarea } from '@grundtone/vue'
import { counterTexts } from '~/utils/grundtoneTexts'
import { initials, insertMention, mentionedIds, mentionQuery, stored, suggestMembers, written } from '~/utils/editor/comments'
import type { Comment, Member } from '~/utils/editor/types'

const MAX_LENGTH = 5000

const props = defineProps<{
  label: string
  action: string
  members: Member[]
  rows: number
  /** The comment being edited. */
  comment?: Comment
  /** Sends what was written; the box is emptied when it says true. */
  send: (input: { text: string; mentions: string[] }) => Promise<boolean>
  /** Opened by a button: takes the cursor, and can be given up. */
  opened?: boolean
}>()
const emit = defineEmits<{ cancel: [] }>()
const { t } = useT()

const names = props.comment?.mentionNames ?? {}
const text = ref(props.comment ? written(props.comment.text, (id) => names[id] || t('Someone')) : '')
/** Those chosen in the list, in order: tells two of the same name apart. */
const picked = ref(props.comment ? mentionedIds(props.comment.text) : [])
const people = computed(() => [...props.members, ...Object.entries(names).filter(([id]) => !props.members.some((m) => m.id === id)).map(([id, name]) => ({ id, name }))])
const body = computed(() => stored(text.value, people.value, picked.value))
/** An id is longer than the name it stands for, and counts as it is stored. */
const room = computed(() => MAX_LENGTH - (body.value.length - text.value.length))

const root = useTemplateRef<HTMLElement>('root')
const area = () => root.value?.querySelector('textarea')
onMounted(() => { if (props.opened) area()?.focus() })

// --- The list of members ---
const listId = useId()
const caret = ref(0)
const closedAt = ref<string | null>(null)
const at = ref(0)
const before = computed(() => text.value.slice(0, caret.value))
const query = computed(() => (closedAt.value === before.value ? null : mentionQuery(before.value)))
const found = computed(() => (query.value === null ? [] : suggestMembers(query.value, props.members)))
watch(found, () => (at.value = 0))
const optionId = (i: number) => `${listId}-${i}`
const readCaret = () => { caret.value = area()?.selectionStart ?? text.value.length }

// GTTextarea puts what it does not know on its frame, not on the text area.
watch([found, at], ([list, i]) => {
  const el = area()
  if (!el) return
  el.setAttribute('aria-autocomplete', 'list')
  if (list.length) {
    el.setAttribute('aria-controls', listId)
    el.setAttribute('aria-activedescendant', optionId(i))
  } else for (const name of ['aria-controls', 'aria-activedescendant']) el.removeAttribute(name)
}, { flush: 'post' })

async function pick(m: Member) {
  const start = insertMention(before.value, m)
  text.value = start + text.value.slice(caret.value).replace(/^ /, '')
  picked.value.push(m.id)
  await nextTick()
  area()?.focus()
  area()?.setSelectionRange(start.length, start.length)
  caret.value = start.length
}

function onKey(e: KeyboardEvent) {
  const n = found.value.length
  if (e.key === 'Escape' && (n || props.opened)) {
    e.stopPropagation()
    if (n) closedAt.value = before.value
    else emit('cancel')
  } else if (!n || e.isComposing) return
  else if (e.key === 'ArrowDown') at.value = (at.value + 1) % n
  else if (e.key === 'ArrowUp') at.value = (at.value + n - 1) % n
  else if (e.key === 'Enter' || e.key === 'Tab') void pick(found.value[at.value]!)
  else return
  e.preventDefault()
}

const sending = ref(false)
async function submit() {
  if (!text.value.trim() || sending.value) return
  sending.value = true
  // What could not be sent stays in the box.
  if (await props.send({ text: body.value, mentions: mentionedIds(body.value) })) {
    text.value = ''
    picked.value = []
  }
  sending.value = false
}
</script>

<template>
  <form ref="root" class="cb" @submit.prevent="submit">
    <div class="cb__field" @keydown="onKey" @input="readCaret" @keyup="readCaret" @click="readCaret">
      <GTTextarea v-model="text" :label="label" :rows="rows" :max-chars="room" v-bind="counterTexts(t)" block />
      <ul v-if="found.length" :id="listId" class="cb__people" role="listbox" :aria-label="t('People you can mention')">
        <li v-for="(m, i) in found" :id="optionId(i)" :key="m.id" class="cb__person" role="option" :aria-selected="i === at" @mousedown.prevent @mousemove="at = i" @click.stop="pick(m)">
          <GTAvatar :initials="initials(m.name)" :name="m.name" size="xs" aria-hidden="true" />{{ m.name }}
        </li>
      </ul>
    </div>
    <div class="cb__actions">
      <GTButton type="submit" size="sm" :disabled="!text.trim()" :loading="sending">{{ action }}</GTButton>
      <GTButton v-if="opened" variant="secondary" size="sm" @click="emit('cancel')">{{ t('Cancel') }}</GTButton>
    </div>
  </form>
</template>

<style scoped>
.cb { display: flex; flex-direction: column; gap: 8px; }
.cb__people { list-style: none; margin: 4px 0 0; padding: 4px; border: 1px solid var(--rz-ink); border-radius: 8px; background: var(--rz-raised); box-shadow: var(--rz-shadow-md); }
.cb__person { display: flex; align-items: center; gap: 8px; min-height: 32px; padding: 0 8px; border-radius: 4px; cursor: pointer; }
.cb__person[aria-selected='true'] { background: var(--rz-selection); color: var(--rz-on-selection); }
.cb__actions { display: flex; gap: 8px; }
</style>
