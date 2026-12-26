<script setup lang="ts">
// A code from an app, or a recovery code instead: one field, so that a password
// manager and the phone's keyboard can fill it and a paste works whole. (US-R016)
// Not grundtone's GTOtpInput: its six boxes have no names of their own, and
// each takes one character, so autofill puts in only the first.
import { GTButton, GTInput } from '@grundtone/vue'

const code = defineModel<string>({ required: true })
const props = defineProps<{ errorText?: string; appOnly?: boolean }>()

const { t } = useT()
const recovery = ref(false)
/** The refusal was about the other kind of code. */
const stale = ref(false)
watch(
  () => props.errorText,
  () => (stale.value = false),
)
const field = useTemplateRef<HTMLElement>('field')

// GTInput has no inputmode of its own.
function keyboard() {
  const input = field.value?.querySelector('input')
  if (input) input.inputMode = recovery.value ? 'text' : 'numeric'
}
onMounted(keyboard)

async function other() {
  recovery.value = !recovery.value
  code.value = ''
  stale.value = true
  keyboard()
  await nextTick()
  field.value?.querySelector('input')?.focus()
}
</script>

<template>
  <div ref="field" class="cof">
    <GTInput
      v-model="code"
      :label="recovery ? t('Recovery code') : t('Code from your app')"
      :help-text="recovery ? t('One of the codes you saved. Each works once.') : t('Six digits')"
      :name="recovery ? 'recovery-code' : 'code'"
      :autocomplete="recovery ? 'off' : 'one-time-code'"
      :error-text="stale ? '' : errorText"
      required
      block
    />
    <div v-if="!appOnly">
      <GTButton variant="link" type="button" @click="other">{{ recovery ? t('Use a code from your app') : t('Use a recovery code instead') }}</GTButton>
    </div>
  </div>
</template>

<style scoped>
.cof {
  display: grid;
  gap: 4px;
  font-size: 13px;
}
</style>
