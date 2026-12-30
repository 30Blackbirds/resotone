<script setup lang="ts">
// Project settings as an overlay section: the settings pages as tabs. The tab
// is in the address (?tab=), so it survives a reload as the route tabs did.
import { GTTabPanel, GTTabs } from '@grundtone/vue'
import { defineAsyncComponent } from 'vue'
import { mayLeaveSection } from '~/composables/useLeaveGuard'

const { t } = useT()
const route = useRoute()
const router = useRouter()

const tabs = computed(() => [
  { id: 'general', label: t('General') },
  { id: 'preview', label: t('Preview') },
  { id: 'members', label: t('Members') },
  { id: 'tokens', label: t('API keys') },
  { id: 'webhooks', label: t('Webhooks') },
  { id: 'profile', label: t('Profile') },
])
const PAGES = {
  general: defineAsyncComponent(() => import('~/pages/settings.vue')),
  preview: defineAsyncComponent(() => import('~/pages/preview-addresses.vue')),
  members: defineAsyncComponent(() => import('~/pages/members.vue')),
  tokens: defineAsyncComponent(() => import('~/pages/tokens.vue')),
  webhooks: defineAsyncComponent(() => import('~/pages/webhooks.vue')),
  profile: defineAsyncComponent(() => import('~/pages/profile.vue')),
}
type TabId = keyof typeof PAGES

const tab = computed<TabId>({
  get: () => {
    const q = route.query.tab
    return typeof q === 'string' && q in PAGES ? (q as TabId) : 'general'
  },
  set: (id) => void router.replace({ query: { ...route.query, tab: id } }),
})
</script>

<template>
  <GTTabs v-model="tab" :tabs="tabs" :before-change="mayLeaveSection" :aria-label="t('Project settings')">
    <GTTabPanel v-for="x in tabs" :id="x.id" :key="x.id">
      <Suspense>
        <component :is="PAGES[x.id as TabId]" />
      </Suspense>
    </GTTabPanel>
  </GTTabs>
</template>
