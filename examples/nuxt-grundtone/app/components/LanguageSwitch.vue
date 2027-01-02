<script setup lang="ts">
const route = useRoute()
const language = useLanguage()
const slug = computed(() => readAddress(route.path).slug)
</script>

<template>
  <nav class="languages" :aria-label="words[language].languages">
    <NuxtLink
      v-for="({ name }, code) in languages"
      :key="code"
      :to="addressOf(slug, code)"
      :lang="code"
      :hreflang="code"
      :aria-current="code === language ? 'true' : undefined"
    >
      {{ name }}
    </NuxtLink>
  </nav>
</template>

<style scoped>
.languages {
  display: flex;
  gap: var(--space-md);
}
.languages a {
  display: inline-flex;
  align-items: center;
  min-height: 2.5rem;
  color: var(--color-text-secondary);
  text-decoration: none;
}
.languages a:hover {
  color: var(--color-text);
  text-decoration: underline;
}
.languages a[aria-current] {
  color: var(--color-text);
  font-weight: var(--font-weight-semibold);
}
</style>
