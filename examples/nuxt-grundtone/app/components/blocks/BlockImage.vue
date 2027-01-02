<script setup lang="ts">
import type { BlockProps, ImageBlock } from '~/utils/blocks'

defineProps<BlockProps<ImageBlock>>()
</script>

<template>
  <figure class="wrap site-block image">
    <SiteImage v-if="block.asset" :asset="block.asset" sizes="(min-width: 80rem) 76rem, 100vw" v-bind="resotoneAttrs({ path: `${path}.asset` })" />
    <figcaption v-if="block.caption" v-bind="resotoneAttrs({ path: `${path}.caption`, text: true })">{{ block.caption }}</figcaption>
  </figure>
</template>

<style scoped>
.image figcaption {
  margin-top: var(--space-sm);
  color: var(--color-text-secondary);
  font-size: var(--font-size-sm);
}
</style>
