<script setup lang="ts">
// Two letters for a person or an organisation, in a circle.
// TODO(grundtone): grundtone has no avatar; replace this with it once it does.
const props = defineProps<{ name: string }>()
const letters = computed(() => {
  const words = props.name.trim().split(/\s+/).filter(Boolean)
  const two = words.length > 1 ? words[0]![0]! + words[1]![0]! : (words[0] ?? '?').slice(0, 2)
  return two.toUpperCase()
})
</script>

<template>
  <span class="ia" aria-hidden="true">{{ letters }}</span>
</template>

<style scoped>
.ia {
  display: inline-grid;
  flex: none;
  place-items: center;
  width: 32px;
  height: 32px;
  border: 1px solid var(--rz-navy);
  border-radius: 50%;
  background: var(--rz-surface);
  color: var(--rz-text);
  font: 600 11px var(--rz-font-mono);
}
</style>
