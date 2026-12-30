<script setup lang="ts">
// Asks for an approval of the page (US-R164): of everyone who can give one, or
// of one of them. Names only: who has which role is for Admins (US-R048).
import { GTAlert, GTButton, GTModal, GTSelect, GTTextarea } from '@grundtone/vue'
import type { Member } from '~/utils/editor/types'
import { characters } from '~/utils/characters'
import { counterTexts } from '~/utils/grundtoneTexts'
import { MAX_COMMENT } from '~/utils/editor/comments'

const props = defineProps<{ title: string; busy: boolean; /** Answers whether it was sent. */ send: (input: { asked?: string; message: string }) => Promise<boolean> }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useT()
const { editor } = useResonans()

const people = ref<Member[] | null>(null)
const failed = ref(false)
const asked = ref('')
const message = ref('')
watch(open, async (o) => {
  if (!o) return
  failed.value = false
  try {
    people.value = await editor.reviewers()
    if (!people.value.some((p) => p.id === asked.value)) asked.value = ''
  } catch {
    failed.value = true
  }
}, { immediate: true })
const options = computed(() => [
  { value: '', label: people.value ? t('Anyone who can approve ({n})', { n: people.value.length }) : t('Anyone who can approve') },
  ...(people.value ?? []).map((p) => ({ value: p.id, label: p.name || t('Someone') })),
])

async function submit() {
  if (props.busy || characters(message.value) > MAX_COMMENT) return
  const sent = await props.send({ asked: asked.value || undefined, message: message.value.trim() })
  // The page says why it was not sent; what was written is here again then.
  open.value = false
  if (sent) message.value = asked.value = ''
}
</script>

<template>
  <GTModal v-model:open="open" :title="t('Send for review')">
    <form id="send-for-review" class="sfr" @submit.prevent="submit">
      <p class="sfr__lead">{{ t('{title} is saved first. You can go on editing while you wait.', { title }) }}</p>
      <GTAlert v-if="failed" variant="error" role="alert">{{ t('Could not load who can approve') }}</GTAlert>
      <GTAlert v-else-if="people && !people.length" variant="warning">{{ t('No one else here can approve pages yet. An Admin can give someone the role Reviewer.') }}</GTAlert>
      <GTSelect v-model="asked" placeholder="" :label="t('Who should look at it?')" :options="options" />
      <GTTextarea v-model="message" :label="t('Message (optional)')" :rows="3" :max-chars="MAX_COMMENT" v-bind="counterTexts(t)" block />
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="open = false">{{ t('Cancel') }}</GTButton>
      <GTButton size="sm" type="submit" form="send-for-review" :loading="busy">{{ t('Send for review') }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.sfr { display: flex; flex-direction: column; gap: 16px; }
.sfr__lead { margin: 0; }
</style>
