<script setup lang="ts">
import { NuxtLink } from '#components'

/** The items of a menu from Resotone. */
defineProps<{ items: MenuItem[] }>()

const route = useRoute()
const language = useLanguage()
const hrefOfItem = (item: MenuItem) => (item.page ? addressOf(item.page.slug, language.value) : hrefOf(item.url ?? '', language.value))
</script>

<template>
  <GTNavList class="menu">
    <GTNavLink
      v-for="item in items"
      :key="item.label"
      :as="NuxtLink"
      :to="hrefOfItem(item)"
      :label="item.label"
      :current="hrefOfItem(item) === route.path"
      :target="item.newTab ? '_blank' : undefined"
    />
  </GTNavList>
</template>

<style scoped>
/* Grundtone draws these for a side menu: one below the other, and with a bar at the page you are on. */
.menu {
  flex-flow: row wrap;
  gap: var(--space-xs) var(--space-lg);
  padding: 0;
}
.menu :deep(a) {
  padding-inline: 0;
}
.menu :deep(a[aria-current]) {
  background: none;
  box-shadow: none;
  text-decoration: underline;
  text-decoration-thickness: 2px;
  text-underline-offset: 0.4em;
}
</style>
