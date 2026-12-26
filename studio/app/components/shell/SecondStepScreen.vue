<script setup lang="ts">
// Stands in place of a page whose role needs a second sign-in step (US-R015).
import { GTCard } from '@grundtone/vue'

const { t } = useT()
const title = computed(() => t('Second sign-in step needed'))
useHead({ title })
</script>

<template>
  <div class="rz-desk__page">
    <GTCard variant="window" :title="t('Sign-in')" class="rz-win">
      <h1 class="step__h">{{ title }}</h1>
      <ShellSecondStepNotice />
    </GTCard>
  </div>
</template>

<style scoped>
.step__h {
  margin: 0 0 16px;
  font-size: 22px;
  line-height: 28px;
  font-weight: 500;
  color: var(--rz-text);
}
</style>
