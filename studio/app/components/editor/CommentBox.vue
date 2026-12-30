<script setup lang="ts">
// The box a comment, a reply or an edit is written in (US-R124, US-R128). "@"
// offers the project's members; the text is sent with their ids in it.
import { GTAvatar, GTButton, GTTextarea } from '@grundtone/vue'
import { characters } from '~/utils/characters'
import { counterTexts } from '~/utils/grundtoneTexts'
import { MAX_COMMENT, initials, mentionedIds, stored, written } from '~/utils/editor/comments'
import type { Comment, Member } from '~/utils/editor/types'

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
const room = computed(() => MAX_COMMENT - (characters(body.value) - characters(text.value)))

const root = useTemplateRef<HTMLElement>('root')
onMounted(() => { if (props.opened) root.value?.querySelector('textarea')?.focus() })

const suggestions = computed(() => props.members.map((m) => ({ value: m.id, label: m.name })))

// Esc closes the list of members first; the field keeps that one to itself.
function giveUp(e: KeyboardEvent) {
  if (!props.opened) return
  e.stopPropagation()
  e.preventDefault()
  emit('cancel')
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
    <GTTextarea
      v-model="text" :label="label" :rows="rows" :max-chars="room" v-bind="counterTexts(t)" block
      :suggestions="suggestions" :suggestions-label="t('People you can mention')" @select="picked.push($event.value)" @keydown.esc="giveUp"
    >
      <template #suggestion="{ suggestion: { label: name } }">
        <span class="cb__person"><GTAvatar :initials="initials(name)" :name="name" size="xs" aria-hidden="true" />{{ name }}</span>
      </template>
    </GTTextarea>
    <div class="cb__actions">
      <GTButton type="submit" size="sm" :disabled="!text.trim()" :loading="sending">{{ action }}</GTButton>
      <GTButton v-if="opened" variant="secondary" size="sm" @click="emit('cancel')">{{ t('Cancel') }}</GTButton>
    </div>
  </form>
</template>

<style scoped>
.cb { display: flex; flex-direction: column; gap: 8px; }
.cb__person { display: flex; align-items: center; gap: 8px; }
.cb__actions { display: flex; gap: 8px; }
</style>
