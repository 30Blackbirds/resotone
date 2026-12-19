<script setup lang="ts">
// A rule with a word in it ("or") between two ways to sign in.
// TODO(grundtone): grundtone has no divider with a label; replace this with it
// once it does.
defineProps<{ label: string }>()
</script>

<template>
  <div class="ad" role="separator" :aria-label="label">
    <span aria-hidden="true">{{ label }}</span>
  </div>
</template>

<style scoped>
.ad {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 16px 0;
  color: var(--rz-text-muted);
  font-size: 12px;
}
.ad::before,
.ad::after {
  content: '';
  flex: 1;
  border-top: 1px solid var(--rz-border);
}
</style>
