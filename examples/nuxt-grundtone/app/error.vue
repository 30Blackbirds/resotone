<script setup lang="ts">
import type { NuxtError } from '#app'

const { error } = defineProps<{ error: NuxtError }>()
const language = useLanguage()
const text = computed(() => words[language.value][error.statusCode === 404 ? 'missing' : 'down'])

useHead({ title: () => text.value.title })
</script>

<template>
  <NuxtLayout name="default">
    <div class="wrap error">
      <p class="error__code">{{ error.statusCode }}</p>
      <h1 class="page-title">{{ text.title }}</h1>
      <p class="lead">{{ text.text }}</p>
      <!-- Not a NuxtLink: a new request leaves the error behind. -->
      <GTButton as="a" :href="addressOf('home', language)" size="lg">{{ words[language].home }}</GTButton>
    </div>
  </NuxtLayout>
</template>

<style scoped>
.error {
  padding-block: var(--space-4xl);
}
.error__code {
  margin: 0 0 var(--space-sm);
  color: var(--color-primary);
  font-weight: var(--font-weight-semibold);
}
.error .lead {
  max-width: 34rem;
  margin: var(--space-md) 0 var(--space-xl);
  color: var(--color-text-secondary);
}
.error .page-title {
  margin: 0;
}
</style>
