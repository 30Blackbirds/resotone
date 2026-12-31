<script setup lang="ts">
// The Activity overlay (US-R340 to US-R346): what happened in the project, what
// waits for the signed-in person, and how much is published.
import { GTButton, GTCluster, GTIcon, GTTabPanel, GTTabs } from '@grundtone/vue'
import ActivityFeed from '~/components/activity/ActivityFeed.vue'
import MentionList from '~/components/activity/MentionList.vue'
import ProjectPulse from '~/components/activity/ProjectPulse.vue'
import WaitingList from '~/components/activity/WaitingList.vue'
import { usePreviewAddresses } from '~/composables/usePreviewAddresses'
import { useTimeZone } from '~/composables/useTimeZone'
import type { ActivityEntry, ActivityQuery } from '~/utils/activity/entries'
import { activityKinds, placeOf } from '~/utils/activity/project'
import { siteOf } from '~/utils/editor/previewAddress'
import type { Member } from '~/utils/editor/types'
import { atLeast } from '~/utils/workspace'

const { t } = useT()
const ws = useWorkspace()
const { editor } = useResonans()
const { zone, load: loadZone } = useTimeZone()

const { data: addresses } = usePreviewAddresses()
const site = computed(() => siteOf(addresses.value?.addresses[0]?.url))

const scope = ref('everyone')
const scopes = computed(() => [
  { id: 'everyone', label: t('Everyone') },
  { id: 'mine', label: t('Mine') },
  { id: 'mentions', label: t('Mentions') },
])
function choose(id: string) {
  scope.value = id
  track('activity.filtered', { by: id })
}

// Kept from tab to tab, and gone when the overlay is closed. An address can
// ask for one kind (?tab=).
const kinds = computed(() => activityKinds(t, ws.role.value))
const { tab } = useRoute().query
const filter = ref({ member: '', kind: kinds.value.some((k) => k.value === tab) ? String(tab) : '' })
const members = ref<Member[]>([])
onMounted(async () => {
  track('activity.opened')
  void loadZone()
  members.value = await editor.members().catch(() => [])
})
const canExport = computed(() => !ws.role.value || atLeast(ws.role.value, 'admin'))
const from = (scope: 'everyone' | 'mine') => ({
  load: (q: ActivityQuery) => editor.activity({ ...q, scope }),
  exportFile: canExport.value ? (q: ActivityQuery) => editor.exportActivity({ ...q, scope }) : undefined,
})
const feed = computed(() => ({
  kinds: kinds.value,
  zone: zone.value,
  placeOf: (e: ActivityEntry) => placeOf(e, ws.role.value),
  note: t('Each page keeps its full history in the editor'),
}))
</script>

<template>
  <div class="ac">
    <GTCluster as="header" align="center" justify="between" class="ac__head">
      <div>
        <h2 class="ac__h">{{ t('Activity') }}</h2>
        <p class="ac__sub">{{ ws.project.value?.name }}<template v-if="site"> · <span class="ac__site">{{ site.host }}</span></template></p>
      </div>
      <GTButton v-if="site" as="a" variant="outlined" raised :href="site.href" target="_blank" rel="noopener noreferrer"><GTIcon name="external-link" size="sm" /> {{ t('Open site') }}</GTButton>
    </GTCluster>
    <WaitingList class="ac__waiting" />
    <GTTabs :model-value="scope" class="ac__tabs rz-feedtabs" :tabs="scopes" variant="segment" :aria-label="t('What happened')" @update:model-value="choose">
      <GTTabPanel id="everyone"><ActivityFeed v-model:filter="filter" :members="members" v-bind="{ ...feed, ...from('everyone') }" /></GTTabPanel>
      <GTTabPanel id="mine"><ActivityFeed v-model:filter="filter" :members="[]" v-bind="{ ...feed, ...from('mine') }" /></GTTabPanel>
      <GTTabPanel id="mentions"><MentionList /></GTTabPanel>
    </GTTabs>
    <ProjectPulse class="ac__pulse" />
  </div>
</template>

<style scoped>
.ac { display: grid; grid-template-columns: minmax(0, 1fr); gap: 24px; font-size: 14px; }
.ac__h { margin: 0; font-size: 22px; font-weight: 500; line-height: 28px; }
.ac__sub { margin: 0; color: var(--rz-text-muted); }
.ac__site { font: 12px var(--rz-font-mono); overflow-wrap: anywhere; }
/* The heading and the box of each part. */
.ac :deep(.ac-title) { margin: 0 0 8px; font-size: 15px; font-weight: 600; line-height: 24px; }
.ac :deep(.ac-box) { border: 1px solid var(--rz-border-strong); border-radius: 6px; background: var(--rz-surface); overflow: hidden; }
/* What waits is first, and beside the rest where there is room for it. */
@media (min-width: 60rem) {
  .ac { grid-template: 'head head' auto 'feed waiting' auto 'feed pulse' 1fr / minmax(0, 1fr) 320px; }
  .ac__head { grid-area: head; }
  .ac__waiting { grid-area: waiting; }
  .ac__tabs { grid-area: feed; }
  .ac__pulse { grid-area: pulse; align-self: start; }
}
</style>
