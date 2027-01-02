<script setup lang="ts">
defineProps<{ site: Site }>()
const language = useLanguage()
</script>

<template>
  <footer class="site-footer">
    <div class="wrap site-footer__row">
      <p>
        <strong v-if="site.siteName">{{ site.siteName }}</strong>
        {{ site.footerText }}
      </p>
      <nav v-if="site.footer.length" :aria-label="words[language].footerMenu">
        <SiteMenu :items="site.footer" />
      </nav>
    </div>
  </footer>
</template>

<style scoped>
.site-footer {
  border-top: 1px solid var(--color-border-light);
}
.site-footer__row {
  display: flex;
  flex-wrap: wrap;
  align-items: start;
  justify-content: space-between;
  gap: var(--space-lg) var(--space-2xl);
  padding-block: var(--space-2xl);
}
.site-footer p {
  margin: 0;
  color: var(--color-text-secondary);
}
.site-footer strong {
  display: block;
  color: var(--color-text);
}
</style>
