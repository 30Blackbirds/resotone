<script setup lang="ts">
import type { BlockProps, QuestionsBlock } from '~/utils/blocks'

defineProps<BlockProps<QuestionsBlock>>()

/** All are open in Studio's preview, where an answer that is folded away could not be edited. */
const isPreview = useRoute().path.startsWith('/preview/')
</script>

<template>
  <section class="wrap site-block questions">
    <h2 v-if="block.heading" v-bind="resotoneAttrs({ path: `${path}.heading`, text: true })">{{ block.heading }}</h2>
    <div>
      <!--
        Around Grundtone: GTDetails takes the question as a prop only, and Studio needs an element
        that holds it. So this is the markup of GTDetails, with its classes.
      -->
      <details v-for="(item, i) in block.questions" :key="i" class="details questions__item" :open="isPreview">
        <summary class="details__summary">
          <span class="details__arrow" aria-hidden="true" />
          <span v-bind="resotoneAttrs({ path: `${path}.questions.${i}.question`, text: true })">{{ item.question }}</span>
        </summary>
        <div class="details__body">
          <p v-bind="resotoneAttrs({ path: `${path}.questions.${i}.answer`, text: true })">{{ item.answer }}</p>
        </div>
      </details>
    </div>
  </section>
</template>

<style scoped>
.questions {
  display: grid;
  gap: var(--space-md) var(--space-2xl);
}
@media (min-width: 56rem) {
  .questions {
    grid-template-columns: 1fr 2fr;
  }
}
.questions__item {
  border-top: 1px solid var(--color-border-light);
  font-size: var(--font-size-base);
}
.questions__item:last-child {
  border-bottom: 1px solid var(--color-border-light);
}
.questions .details__summary {
  padding-block: var(--space-md);
  color: var(--color-text);
  font-weight: var(--font-weight-semibold);
}
.questions .details__body {
  max-width: 40rem;
  padding: 0 0 var(--space-md) calc(1em + var(--space-sm));
  color: var(--color-text-secondary);
}
</style>
