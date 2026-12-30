<script setup lang="ts">
// The question before an organisation or a project is deleted: the slot says
// what is lost and what can be restored, and the button works once the address
// is typed. The server compares the address too.
import { GTInput } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import type { ConfirmAction } from '~/utils/telemetry'

const props = defineProps<{
  action: ConfirmAction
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
const dialog = useTemplateRef<InstanceType<typeof ConfirmDialog>>('dialog')

const typed = ref('')
watch(open, () => (typed.value = ''))
const ready = computed(() => !!props.address && typed.value.trim() === props.address && !props.busy && !props.stale)
function confirm() {
  if (ready.value) emit('confirm', typed.value.trim())
}
</script>

<template>
  <ConfirmDialog
    ref="dialog"
    :action="action"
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
    <form class="ca" @submit.prevent="ready && dialog?.accept()">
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
  </ConfirmDialog>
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
