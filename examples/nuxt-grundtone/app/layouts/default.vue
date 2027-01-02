<script setup lang="ts">
const language = useLanguage()
const site = await useSite()

useHead({
  htmlAttrs: { lang: language },
  titleTemplate: (title) => [title, site.value.siteName].filter(Boolean).join(' · '),
})
</script>

<template>
  <div class="site">
    <GTSkipLink href="#main">{{ words[language].skip }}</GTSkipLink>
    <SiteHeader :site="site" />
    <main id="main" tabindex="-1">
      <slot />
    </main>
    <SiteFooter :site="site" />
  </div>
</template>
