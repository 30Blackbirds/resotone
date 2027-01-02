<script setup lang="ts">
const language = useLanguage()
const site = await useSite()

useHead({
  htmlAttrs: { lang: language },
  titleTemplate: (title) => [title, site.value.siteName].filter(Boolean).join(' · '),
})

/**
 * Around Resotone: when an editor types on the page in Studio, a click or a space in a text that is
 * in a link or a question also follows the link or folds the question. Nothing else on this site can
 * be typed in, so for a visitor this does nothing.
 */
function stayWhileTyping(click: Event) {
  if (document.activeElement?.hasAttribute('contenteditable')) click.preventDefault()
}
</script>

<template>
  <div class="site">
    <GTSkipLink href="#main">{{ words[language].skip }}</GTSkipLink>
    <SiteHeader :site="site" />
    <main id="main" tabindex="-1" @click.capture="stayWhileTyping">
      <slot />
    </main>
    <SiteFooter :site="site" />
  </div>
</template>
