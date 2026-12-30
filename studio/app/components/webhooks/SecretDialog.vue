<script setup lang="ts">
// The signing secret of a webhook, shown once (US-R331): the server keeps it
// encrypted and gives it in no other answer. Only Done closes it, so a stray
// click does not lose it.
import { GTButton, GTCopyBox, GTModal } from '@grundtone/vue'
import { copyTexts } from '~/utils/grundtoneTexts'

defineProps<{ name: string }>()
/** '' when there is none to show. */
const secret = defineModel<string>({ required: true })
const { t } = useT()
</script>

<template>
  <GTModal :open="!!secret" persistent :title="t('The secret of {name}', { name })" @update:open="(v: boolean) => v || (secret = '')">
    <GTCopyBox :heading="t('You cannot see this again')" :value="secret" :hint="t('Your receiver checks the signature of each call with it. Keep it on your server.')" v-bind="copyTexts(t)" />
    <template #footer>
      <GTButton variant="primary" @click="secret = ''">{{ t('Done') }}</GTButton>
    </template>
  </GTModal>
</template>
