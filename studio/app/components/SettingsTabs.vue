<script setup lang="ts">
// Settings is one place with tabs, as in the design prototype. Each tab is its
// own page, so a tab can be linked to and reloaded.
import { IN_OVERLAY } from '~/composables/useShell'

const { t } = useT()
// In the Project settings overlay the overlay draws the tabs itself.
const inOverlay = inject(IN_OVERLAY, false)
const route = useRoute()
const tabs = computed(() => [
  { to: '/settings', label: t('General') },
  { to: '/preview-addresses', label: t('Preview') },
  { to: '/members', label: t('Members') },
  { to: '/tokens', label: t('API keys') },
  { to: '/webhooks', label: t('Webhooks') },
  { to: '/profile', label: t('Profile') },
])
</script>

<template>
  <div v-if="!inOverlay" class="st">
    <h1 class="st__title">{{ t('Settings') }}</h1>
    <nav class="st__tabs" :aria-label="t('Settings')">
      <NuxtLink
        v-for="tab in tabs"
        :key="tab.to"
        :to="tab.to"
        class="st__tab"
        active-class=""
        exact-active-class=""
        :class="{ on: route.path === tab.to }"
        :aria-current="route.path === tab.to ? 'page' : undefined"
      >
        {{ tab.label }}
      </NuxtLink>
    </nav>
  </div>
</template>

<style scoped>
.st {
  display: flex;
  flex-direction: column;
  gap: 28px;
  margin-bottom: 28px;
}
.st__title {
  margin: 0;
  font-size: 40px;
  line-height: 1.1;
  font-weight: 600;
  letter-spacing: -0.02em;
}
.st__tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}
.st__tab {
  display: flex;
  align-items: center;
  min-height: 44px;
  padding: 0 16px;
  border-radius: 8px;
  color: var(--rz-text);
}
.st__tab:hover {
  background: var(--rz-bg-subtle);
}
.st__tab.on {
  background: var(--rz-primary-tint);
  color: var(--rz-primary-tint-text);
  font-weight: 600;
}
</style>
