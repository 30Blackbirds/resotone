<script setup lang="ts">
// TODO(grundtone): grundtone has no empty state. Replace this with the
// grundtone component when it ships (asked of the grundtone lead).
defineProps<{ title: string; text?: string }>()
</script>

<template>
  <div class="es" role="status">
    <p class="es__title">{{ title }}</p>
    <p v-if="text" class="es__text">{{ text }}</p>
    <slot />
  </div>
</template>

<style scoped>
.es {
  display: grid;
  justify-items: center;
  gap: var(--space-sm);
  padding: var(--space-xl) var(--space-md);
  text-align: center;
}
.es__title {
  margin: 0;
  font-weight: var(--font-weight-semibold);
}
.es__text {
  margin: 0;
  color: var(--color-text-secondary);
}
</style>
