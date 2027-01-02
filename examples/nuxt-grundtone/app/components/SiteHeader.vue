<script setup lang="ts">
defineProps<{ site: Site }>()

const route = useRoute()
const language = useLanguage()
const text = computed(() => words[language.value])

// ---- The menu on a phone ----
const open = ref(false)
const button = useTemplateRef<HTMLButtonElement>('button')
watch(() => route.fullPath, () => (open.value = false))
function closeWithKey() {
  if (!open.value) return
  open.value = false
  button.value?.focus()
}
</script>

<template>
  <header class="site-header" @keydown.esc="closeWithKey">
    <div class="wrap site-header__row">
      <NuxtLink class="site-header__name" :to="addressOf('home', language)">{{ site.siteName ?? text.home }}</NuxtLink>
      <button ref="button" type="button" class="site-header__button" :aria-expanded="open" aria-controls="menu" @click="open = !open">
        <GTIcon :name="open ? 'close' : 'menu'" />
        {{ text.menu }}
      </button>
      <div id="menu" class="site-header__menu" :class="{ 'site-header__menu--open': open }">
        <nav v-if="site.header.length" :aria-label="text.mainMenu">
          <SiteMenu :items="site.header" />
        </nav>
        <div class="site-header__choices">
          <LanguageSwitch />
          <ThemeSwitch />
        </div>
      </div>
    </div>
  </header>
</template>

<style scoped>
.site-header {
  border-bottom: 1px solid var(--color-border-light);
}
.site-header__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  padding-block: var(--space-md);
}
.site-header__name {
  color: var(--color-text);
  font-size: var(--font-size-lg);
  font-weight: var(--font-weight-bold);
  letter-spacing: -0.01em;
  text-decoration: none;
}
.site-header__button {
  display: inline-flex;
  align-items: center;
  gap: var(--space-xs);
  min-height: 2.75rem;
  padding-inline: var(--space-sm);
  border: 1px solid var(--color-border-strong);
  border-radius: var(--radius-md);
  background: none;
  color: var(--color-text);
  font-weight: var(--font-weight-medium);
  cursor: pointer;
}
.site-header__menu {
  display: none;
  width: 100%;
  padding-top: var(--space-md);
}
.site-header__menu--open {
  display: block;
}
.site-header__menu :deep(.menu) {
  flex-direction: column;
}
.site-header__menu :deep(a) {
  font-size: var(--font-size-lg);
}
.site-header__choices {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: var(--space-md);
  padding-top: var(--space-sm);
  border-top: 1px solid var(--color-border-light);
}
.site-header__choices :deep(a) {
  font-size: var(--font-size-base);
}
@media (min-width: 48rem) {
  .site-header__button {
    display: none;
  }
  .site-header__menu {
    display: flex;
    align-items: center;
    gap: var(--space-2xl);
    width: auto;
    padding: 0;
  }
  .site-header__menu :deep(.menu) {
    flex-direction: row;
  }
  .site-header__menu :deep(a) {
    font-size: var(--font-size-base);
  }
  .site-header__choices {
    gap: var(--space-md);
    margin: 0;
    padding: 0;
    border: 0;
  }
}
</style>
