<script setup lang="ts">
// The Activity overlay: what happened in the project, for everyone in it, and
// what the project uses, for its Admins (US-R347). The tab of the second is in
// the address (?tab=usage).
import { GTButton, GTCluster, GTIcon, GTTabPanel, GTTabs } from '@grundtone/vue'
import ProjectHappened from '~/components/activity/ProjectHappened.vue'
import ProjectUsage from '~/components/activity/ProjectUsage.vue'
import { usePreviewAddresses } from '~/composables/usePreviewAddresses'
import { siteOf } from '~/utils/editor/previewAddress'
import { atLeast } from '~/utils/workspace'

const { t } = useT()
const ws = useWorkspace()

const { data: addresses } = usePreviewAddresses()
const site = computed(() => siteOf(addresses.value?.addresses[0]?.url))
onMounted(() => track('activity.opened'))

/** Exports and usage are for Admins; without sign-in there are no roles. */
const admin = computed(() => !ws.role.value || atLeast(ws.role.value, 'admin'))

const route = useRoute()
const router = useRouter()
const tab = computed(() => (route.query.tab === 'usage' ? 'usage' : 'happened'))
const tabs = computed(() => [
  { id: 'happened', label: t('What happened') },
  { id: 'usage', label: t('Usage') },
])
const open = (id: string) => router.push({ query: { ...route.query, tab: id === 'usage' ? id : undefined } })
</script>

<template>
  <div class="ac">
    <GTCluster as="header" align="center" justify="between">
      <div>
        <h2 class="ac__h">{{ t('Activity') }}</h2>
        <p class="ac__sub">{{ ws.project.value?.name }}<template v-if="site"> · <span class="ac__site">{{ site.host }}</span></template></p>
      </div>
      <GTButton v-if="site" as="a" variant="outlined" raised :href="site.href" target="_blank" rel="noopener noreferrer"><GTIcon name="external-link" size="sm" /> {{ t('Open site') }}</GTButton>
    </GTCluster>
    <GTTabs v-if="admin" :model-value="tab" class="ac__tabs rz-feedtabs" :tabs="tabs" variant="segment" fit :aria-label="t('Activity')" @update:model-value="open">
      <GTTabPanel id="happened"><ProjectHappened can-export /></GTTabPanel>
      <GTTabPanel id="usage"><ProjectUsage /></GTTabPanel>
    </GTTabs>
    <ProjectHappened v-else :can-export="false" />
  </div>
</template>

<style scoped>
.ac { display: grid; grid-template-columns: minmax(0, 1fr); gap: 24px; font-size: 14px; }
.ac__h { margin: 0; font-size: 22px; font-weight: 500; line-height: 28px; }
.ac__sub { margin: 0; color: var(--rz-text-muted); }
.ac__site { font: 12px var(--rz-font-mono); overflow-wrap: anywhere; }
.ac__tabs { margin-top: -8px; }
/* The heading and the box of each part. */
.ac :deep(.ac-title) { margin: 0 0 8px; font-size: 15px; font-weight: 600; line-height: 24px; }
.ac :deep(.ac-box) { border: 1px solid var(--rz-border-strong); border-radius: 6px; background: var(--rz-surface); overflow: hidden; }
</style>
