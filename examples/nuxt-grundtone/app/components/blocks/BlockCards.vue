<script setup lang="ts">
import type { BlockProps, CardsBlock } from '~/utils/blocks'

defineProps<BlockProps<CardsBlock>>()
</script>

<template>
  <section class="wrap site-block cards">
    <!--
      Around Grundtone: GTCard takes the title as a prop only, and Studio needs an element that holds
      it. So this is the markup of GTCard, with its classes. BlockQuestions.vue does the same.
    -->
    <article v-for="(card, i) in block.features" :key="i" class="card card--bordered">
      <div class="card__content">
        <GTIcon v-if="card.icon" :name="card.icon" class="cards__icon" />
        <h3 class="card__title" v-bind="resotoneAttrs({ path: `${path}.features.${i}.title`, text: true })">{{ card.title }}</h3>
        <p v-if="card.body" v-bind="resotoneAttrs({ path: `${path}.features.${i}.body`, text: true })">{{ card.body }}</p>
      </div>
    </article>
  </section>
</template>

<style scoped>
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 20rem), 1fr));
  gap: var(--space-lg);
}
.cards__icon {
  margin-bottom: var(--space-sm);
  color: var(--color-primary);
}
.cards p {
  margin: 0;
  color: var(--color-text-secondary);
}
</style>
