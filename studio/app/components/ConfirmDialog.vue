<script setup lang="ts">
// The question before something that is hard to take back (US-R140). Every
// question in Studio is asked with this one, so what was asked and what was
// answered is counted here and nowhere else: the name of the action only,
// never what it was about. The words and the rest go to GTConfirmDialog.
import { GTConfirmDialog } from '@grundtone/vue'
import { track, type ConfirmAction } from '~/utils/telemetry'

const props = defineProps<{ open: boolean; title: string; action: ConfirmAction }>()
const emit = defineEmits<{ 'update:open': [open: boolean]; confirm: [] }>()

// One question has one answer, also when the action fails and is tried again.
let answered = true
watch(() => props.open, (open) => {
  if (!open) return
  answered = false
  track('confirm.shown', { action: props.action })
}, { immediate: true })
function answer(name: 'confirm.accepted' | 'confirm.cancelled') {
  if (answered) return
  answered = true
  track(name, { action: props.action })
}
function accept() {
  answer('confirm.accepted')
  emit('confirm')
}
/** For a form in the dialog that Enter sends. */
defineExpose({ accept })
</script>

<template>
  <GTConfirmDialog :open="open" :title="title" @update:open="(v: boolean) => emit('update:open', v)" @confirm="accept" @cancel="answer('confirm.cancelled')">
    <slot />
  </GTConfirmDialog>
</template>
