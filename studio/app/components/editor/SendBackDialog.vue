<script setup lang="ts">
// Sends a page back with what should change (US-R165). The message is a comment
// on the page too, so it is never empty.
import { GTButton, GTModal, GTTextarea } from '@grundtone/vue'
import { characters } from '~/utils/characters'
import { MAX_COMMENT } from '~/utils/editor/comments'
import { counterTexts } from '~/utils/grundtoneTexts'

const props = defineProps<{ to: string; busy: boolean; /** Answers whether it was sent. */ send: (message: string) => Promise<boolean> }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useT()
const message = ref('')
const error = ref('')
watch(message, () => (error.value = ''))

async function submit() {
  if (props.busy || characters(message.value) > MAX_COMMENT) return
  if (!message.value.trim()) {
    error.value = t('Write what should change first')
    return
  }
  const sent = await props.send(message.value.trim())
  open.value = false
  if (sent) message.value = ''
}
</script>

<template>
  <GTModal v-model:open="open" :title="t('Send the page back')">
    <form id="send-back" class="sb" novalidate @submit.prevent="submit">
      <p class="sb__lead">{{ t('{name} sees your message on the page and under Comments.', { name: to }) }}</p>
      <GTTextarea v-model="message" :label="t('What should change?')" :error-text="error" :rows="4" :max-chars="MAX_COMMENT" v-bind="counterTexts(t)" required block />
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="open = false">{{ t('Cancel') }}</GTButton>
      <GTButton size="sm" type="submit" form="send-back" :loading="busy">{{ t('Send back') }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.sb { display: flex; flex-direction: column; gap: 16px; }
.sb__lead { margin: 0; }
</style>
