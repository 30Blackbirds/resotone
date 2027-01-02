<script setup lang="ts">
import type { ActionBlock, BlockProps } from '~/utils/blocks'

defineProps<BlockProps<ActionBlock>>()
</script>

<template>
  <section class="wrap site-block">
    <div class="action">
      <h2 v-if="block.heading" v-bind="resotoneAttrs({ path: `${path}.heading`, text: true })">{{ block.heading }}</h2>
      <SiteLink :href="block.href">
        <span v-bind="resotoneAttrs({ path: `${path}.label`, text: true })">{{ block.label }}</span>
      </SiteLink>
    </div>
  </section>
</template>

<style scoped>
.action {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-lg);
  padding: clamp(var(--space-lg), 4vw, var(--space-2xl));
  border-radius: var(--radius-xl);
  background: var(--color-surface-alt);
}
.action h2 {
  max-width: 30rem;
  margin: 0;
}
</style>
