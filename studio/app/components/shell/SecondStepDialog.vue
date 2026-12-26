<script setup lang="ts">
// Says the same over the page when a call was refused for the step (US-R015):
// what the person typed is still there when they close it.
import { GTModal } from '@grundtone/vue'

const { t } = useT()
const { dialog } = useSecondStep()
</script>

<template>
  <GTModal v-model:open="dialog" variant="window" :title="t('Second sign-in step needed')">
    <ShellSecondStepNotice />
  </GTModal>
</template>
