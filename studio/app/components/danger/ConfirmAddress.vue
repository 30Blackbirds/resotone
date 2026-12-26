<script setup lang="ts">
// The question before an organisation or a project is deleted: the slot says
// what is lost and what can be restored, and the button works once the address
// is typed. The server compares the address too.
import { GTConfirmDialog, GTInput } from '@grundtone/vue'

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

const typed = ref('')
watch(open, () => (typed.value = ''))
const ready = computed(() => !!props.address && typed.value.trim() === props.address && !props.busy && !props.stale)
function confirm() {
  if (ready.value) emit('confirm', typed.value.trim())
}
</script>

<template>
  <GTConfirmDialog
    v-model:open="open"
    :title="title"
    :confirm-label="confirmLabel"
    :cancel-label="t('Cancel')"
    :confirm-disabled="!ready"
    :loading="busy"
    initial-focus="input"
    destructive
    @confirm="confirm"
  >
    <form class="ca" @submit.prevent="confirm">
      <slot />
      <!-- There before the address is known, so that it has the focus from the start. -->
      <GTInput
        v-if="address || !error"
        v-model="typed"
        :label="t('Type {address} to confirm', { address: address ?? '…' })"
        block
        required
        autocomplete="off"
      />
      <DangerRefusal :error="error" :stale="stale" @reload="$emit('reload')" />
    </form>
  </GTConfirmDialog>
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
