<script setup lang="ts">
import type { BlockProps, SectionBlock } from '~/utils/blocks'

/** The heading of what comes after it, such as a row of cards. */
defineProps<BlockProps<SectionBlock>>()
</script>

<template>
  <header :id="block.anchor" class="wrap site-block section-header">
    <p v-if="block.eyebrow" v-bind="resotoneAttrs({ path: `${path}.eyebrow`, text: true })">{{ block.eyebrow }}</p>
    <h2 v-bind="resotoneAttrs({ path: `${path}.heading`, text: true })">{{ block.heading }}</h2>
    <p v-if="block.lead" class="lead" v-bind="resotoneAttrs({ path: `${path}.lead`, text: true })">{{ block.lead }}</p>
  </header>
</template>

<style scoped>
.section-header p {
  max-width: 40rem;
  margin: 0;
  color: var(--color-text-secondary);
}
</style>
