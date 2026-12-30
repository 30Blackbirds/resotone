<script setup lang="ts">
// A translated sentence with something else than text in it: each {name} of the
// sentence is the slot of that name.
const props = defineProps<{ text: string }>()
/** Text and names in turn. */
const parts = computed(() => props.text.split(/\{(\w+)\}/))
</script>

<template>
  <template v-for="(part, i) in parts" :key="i"><slot v-if="i % 2" :name="part" /><template v-else>{{ part }}</template></template>
</template>
