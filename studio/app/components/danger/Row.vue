<script setup lang="ts">
// One thing that changes access or removes something: what it is and does on
// the left, its button on the right.
defineProps<{ title: string; text: string }>()
</script>

<template>
  <div class="dr">
    <div class="dr__main">
      <div class="dr__title">{{ title }}</div>
      <div class="dr__text">{{ text }}</div>
    </div>
    <slot />
  </div>
</template>

<style scoped>
.dr {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 16px;
  margin-top: 16px;
  padding-top: 16px;
  border-top: 1px solid var(--rz-border);
}
.dr__main {
  flex: 1 1 260px;
}
.dr__title {
  font-weight: 500;
  color: var(--rz-text);
}
.dr__text {
  color: var(--rz-text-muted);
}
</style>
