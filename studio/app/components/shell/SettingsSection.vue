<script setup lang="ts">
// Project settings in its window (US-R321): a menu of pages at the left and the
// open page beside it. Each page has its own address (?tab=) and its own Save.
import { GTNavLink } from '@grundtone/vue'
import { defineAsyncComponent, type Component } from 'vue'
import { mayChange, pageToShow, rememberPage, settingsMenu, type SettingsPageId } from '~/utils/settingsPages'

const { t } = useT()
const route = useRoute()
const router = useRouter()
const ws = useWorkspace()

const PAGES: Record<SettingsPageId, Component> = {
  project: defineAsyncComponent(() => import('~/components/settings/ProjectPage.vue')),
  preview: defineAsyncComponent(() => import('~/components/settings/PreviewPage.vue')),
  languages: defineAsyncComponent(() => import('~/components/settings/LanguagesPage.vue')),
  webhooks: defineAsyncComponent(() => import('~/components/settings/WebhooksPage.vue')),
  keys: defineAsyncComponent(() => import('~/components/settings/KeysPage.vue')),
  media: defineAsyncComponent(() => import('~/components/settings/MediaPage.vue')),
  members: defineAsyncComponent(() => import('~/components/settings/MembersPage.vue')),
  danger: defineAsyncComponent(() => import('~/components/settings/DangerPage.vue')),
}
const WebhookRunsPage = defineAsyncComponent(() => import('~/components/settings/WebhookRunsPage.vue'))
/** A Publisher starts builds, and sees no address of a webhook. */
const shown = computed(() => (page.value === 'webhooks' && !mayChange('webhooks', ws.role.value) ? WebhookRunsPage : page.value && PAGES[page.value]))
const uid = useId()
const menu = computed(() => settingsMenu(t, ws.role.value))
const page = computed(() => pageToShow(route.query.tab, ws.role.value))
const place = (tab: SettingsPageId) => ({ ...route.query, tab })
watch(
  page,
  (id) => {
    if (!id) return
    rememberPage(id)
    track('project.settings_opened', { page: id })
    // The address names the page, also when it was opened without one.
    if (route.query.tab !== id) void router.replace({ query: place(id) })
  },
  { immediate: true },
)

const href = (id: SettingsPageId) => `?${new URLSearchParams(place(id) as Record<string, string>)}`
/** The router changes the page, and asks about unsaved changes first. A click
 *  that asks for a new tab is the browser's. */
function open(e: MouseEvent, id: SettingsPageId) {
  if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
  e.preventDefault()
  if (id !== page.value) void router.push({ query: place(id) })
}
</script>

<template>
  <div v-if="page" class="ss">
    <nav class="ss__menu" :aria-label="t('Project settings')">
      <div v-for="(g, i) in menu" :key="g.label">
        <h3 :id="`${uid}-${i}`" class="ss__group">{{ g.label }}</h3>
        <ul class="ss__list" :aria-labelledby="`${uid}-${i}`">
          <GTNavLink v-for="p in g.pages" :key="p.id" :label="p.label" :href="href(p.id)" :current="p.id === page" @click="open($event, p.id)" />
        </ul>
      </div>
    </nav>
    <Suspense>
      <component :is="shown" :key="page" />
      <template #fallback><p role="status">{{ t('Loading…') }}</p></template>
    </Suspense>
  </div>
  <p v-else>
    {{ t('You cannot see the settings of this project.') }}
    <OrganisationContacts v-if="ws.org.value" :org-id="ws.org.value.id" />
  </p>
</template>

<style scoped>
.ss {
  display: grid;
  grid-template-columns: 220px minmax(0, 1fr);
  align-items: start;
  gap: var(--space-lg, 24px);
  max-width: 1040px;
  margin-inline: auto;
}
.ss__group {
  margin: 0;
  padding: 16px 12px 4px;
  color: var(--rz-text-muted);
  font-size: 12px;
  font-weight: 400;
}
.ss__menu > :first-child .ss__group {
  padding-top: 0;
}
.ss__list {
  display: grid;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
/* As the menu at the left of Global settings. */
.ss__list :deep(.gt-nav-link__link) {
  min-height: 32px;
  padding: 4px 12px;
  border: 1px solid transparent;
  border-radius: var(--rz-radius-sm);
  font-size: inherit;
  font-weight: inherit;
}
.ss__list :deep(.gt-nav-link__link:hover) {
  background: var(--rz-surface);
}
.ss__list :deep(.gt-nav-link--current > .gt-nav-link__row > .gt-nav-link__link) {
  border-color: var(--rz-ink);
  background: var(--rz-selection-soft);
  box-shadow: none;
  color: var(--rz-ink);
  font-weight: inherit;
}
/* No room for two columns: the menu above the page, its groups side by side. */
@media (max-width: 47.99rem) {
  .ss {
    grid-template-columns: minmax(0, 1fr);
  }
  .ss__menu {
    columns: 2;
    column-gap: 16px;
  }
  .ss__menu > * {
    break-inside: avoid;
  }
}
</style>
