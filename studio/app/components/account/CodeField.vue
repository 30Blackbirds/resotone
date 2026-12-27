<script setup lang="ts">
// A code from an app, in a box per digit, or a recovery code in one field
// instead. A paste and a password manager fill all six boxes at once. (US-R016)
import { GTButton, GTInput, GTOtpInput } from '@grundtone/vue'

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
const shownError = computed(() => (stale.value ? '' : props.errorText))
const field = useTemplateRef<HTMLElement>('field')

async function other() {
  recovery.value = !recovery.value
  code.value = ''
  stale.value = true
  await nextTick()
  field.value?.querySelector('input')?.focus()
}
</script>

<template>
  <div ref="field" class="cof">
    <GTInput
      v-if="recovery"
      v-model="code"
      :label="t('Recovery code')"
      :help-text="t('One of the codes you saved. Each works once.')"
      name="recovery-code"
      autocomplete="off"
      :error-text="shownError"
      required
      block
    />
    <GTOtpInput
      v-else
      v-model="code"
      :label="t('Code from your app')"
      :help-text="t('Six digits')"
      :digit-label="(n: number, total: number) => t('Digit {n} of {total}', { n, total })"
      :error-text="shownError"
      name="app-code"
      required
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
