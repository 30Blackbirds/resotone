<script setup lang="ts">
// The question before an organisation or a project is deleted: the slot says
// what is lost and what can be restored, and the button works once the address
// is typed. The server compares the address too.
import { GTButton, GTInput, GTModal } from '@grundtone/vue'

const props = defineProps<{
  title: string
  /** The address to type; undefined until it is known. */
  address?: string
  confirmLabel: string
  busy: boolean
  error: string
  /** Somebody else changed it: it must be reloaded first. */
  stale: boolean
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ confirm: [typed: string]; reload: [] }>()
const { t } = useT()
const id = useId()

const typed = ref('')
watch(open, () => (typed.value = ''))
const ready = computed(() => !!props.address && typed.value.trim() === props.address && !props.busy && !props.stale)
function confirm() {
  if (ready.value) emit('confirm', typed.value.trim())
}
</script>

<template>
  <GTModal v-model:open="open" :title="title" :close-label="t('Close')" initial-focus="input">
    <form :id="id" class="ca" @submit.prevent="confirm">
      <slot />
      <GTInput
        v-if="address"
        v-model="typed"
        :label="t('Type {address} to confirm', { address })"
        block
        required
        autocomplete="off"
      />
      <DangerRefusal :error="error" :stale="stale" @reload="$emit('reload')" />
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="open = false">{{ t('Cancel') }}</GTButton>
      <GTButton variant="negative" size="sm" type="submit" :form="id" :loading="busy" :disabled="!ready">{{ confirmLabel }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.ca {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.ca :deep(p),
.ca :deep(ul) {
  margin: 0;
}
</style>
