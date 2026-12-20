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
  gap: 0.5rem;
  padding: 2rem 1rem;
  text-align: center;
}
.es__title {
  margin: 0;
  font-weight: 600;
}
.es__text {
  margin: 0;
  color: var(--rz-text-muted);
}
</style>
