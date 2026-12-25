<script setup lang="ts">
// The one question before unsaved changes are lost (US-R010, US-R101,
// US-R130): "Leave without saving?" for the page, "Discard unsaved changes?"
// when only the window over it closes or is replaced.
import { GTConfirmDialog } from '@grundtone/vue'
import { useLeaveQuestion } from '~/composables/useLeaveGuard'

const { t } = useT()
const { asking, settle } = useLeaveQuestion()

const WORDS = {
  page: {
    title: t('Leave without saving?'),
    message: t('Your unsaved changes will be lost.'),
    confirmLabel: t('Leave'),
    cancelLabel: t('Stay'),
  },
  overlay: { title: t('Discard unsaved changes?'), message: undefined, confirmLabel: t('Discard'), cancelLabel: t('Keep editing') },
}
// The words stay while the answered question goes away.
const words = shallowRef(WORDS.page as (typeof WORDS)[keyof typeof WORDS])
watch(asking, (what) => what && (words.value = WORDS[what]), { immediate: true })
</script>

<template>
  <GTConfirmDialog
    :close-label="t('Close')"
    :open="asking !== null"
    v-bind="words"
    destructive
    @update:open="(v: boolean) => !v && settle(false)"
    @confirm="settle(true)"
  />
</template>
