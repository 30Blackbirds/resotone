<script setup lang="ts">
// The language of Studio itself (US-R011), chosen from the user menu. A choice
// counts at once: the dialog is in the new language when it is made.
import { GTAlert, GTButton, GTModal, GTRadioGroup } from '@grundtone/vue'
import { LANGUAGES } from '~/i18n/languages'

const { t, locale } = useT()
const shell = useShell()
const ws = useWorkspace()
const open = computed(() => shell.dialog.value === 'language')
const close = () => (shell.dialog.value = null)
const options = LANGUAGES.map((l) => ({ value: l.code, label: l.name }))

const failed = ref(false)
watch(open, () => (failed.value = false))
async function choose(code: string) {
  failed.value = false
  try {
    await ws.chooseLanguage(code)
  } catch {
    failed.value = true
  }
}
</script>

<template>
  <GTModal :open="open" :title="t('Language')" @update:open="(v: boolean) => !v && close()">
    <GTRadioGroup
      :model-value="locale"
      name="interface-language"
      :label="t('The language of Resotone itself')"
      :help-text="t('Your content keeps its own languages.')"
      :options="options"
      @update:model-value="choose"
    />
    <GTAlert v-if="failed" variant="error" role="alert">{{ t('The language could not be saved. Try again.') }}</GTAlert>
    <template #footer>
      <GTButton variant="primary" @click="close">{{ t('Close') }}</GTButton>
    </template>
  </GTModal>
</template>
