<script setup lang="ts">
// Something to copy and pass on: a new token, or an invitation's link.
const props = defineProps<{ heading: string; value: string; hint?: string }>()
const { t } = useT()

const copied = ref(false)
const failed = ref(false)
watch(() => props.value, () => (copied.value = failed.value = false))
async function copy() {
  try {
    await navigator.clipboard.writeText(props.value)
    copied.value = true
    failed.value = false
  } catch {
    copied.value = false
    failed.value = true
  }
}
</script>

<template>
  <div class="rz-secret" role="status">
    <span class="rz-secret__head">{{ heading }}</span>
    <div class="rz-secret__row">
      <code>{{ value }}</code>
      <button type="button" class="rz-btn rz-btn--gold" @click="copy">{{ copied ? t('Copied') : t('Copy') }}</button>
    </div>
    <span v-if="failed" class="rz-field__hint">{{ t('Select and copy the text') }}</span>
    <span v-if="hint" class="rz-field__hint">{{ hint }}</span>
  </div>
</template>

<style scoped>
.rz-secret__row {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}
/* The box is dark in both themes, so the page's muted text would not show. */
.rz-secret .rz-field__hint {
  color: inherit;
}
</style>
