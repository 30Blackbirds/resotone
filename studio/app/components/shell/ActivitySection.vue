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

// Kept from tab to tab, and gone when the overlay is closed.
const filter = ref({ member: '', kind: '' })
const members = ref<Member[]>([])
onMounted(async () => {
  track('activity.opened')
  void loadZone()
  members.value = await editor.members().catch(() => [])
})
const feed = computed(() => ({
  kinds: activityKinds(t, ws.role.value),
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
    <GTTabs :model-value="scope" class="ac__tabs" :tabs="scopes" variant="segment" :aria-label="t('What happened')" @update:model-value="choose">
      <GTTabPanel id="everyone"><ActivityFeed v-model:filter="filter" v-bind="feed" :members="members" :load="(q: ActivityQuery) => editor.activity({ ...q, scope: 'everyone' })" /></GTTabPanel>
      <GTTabPanel id="mine"><ActivityFeed v-model:filter="filter" v-bind="feed" :members="[]" :load="(q: ActivityQuery) => editor.activity({ ...q, scope: 'mine' })" /></GTTabPanel>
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
.ac__tabs {
  --gt-tabs-background: none;
  --gt-tabs-border: 0;
  --gt-tabs-active-background: var(--rz-selection-soft);
  --gt-tabs-active-shadow: 0 0 0 1px var(--rz-ink);
  font-size: inherit;
}
.ac__tabs > :deep(.gt-tabs__list) { width: fit-content; padding: 1px; }
.ac__tabs > :deep(.gt-tabs__list .gt-tabs__tab) { flex: none; min-height: 28px; padding: 0 12px; }
/* What waits is first, and beside the rest where there is room for it. */
@media (min-width: 60rem) {
  .ac { grid-template: 'head head' auto 'feed waiting' auto 'feed pulse' 1fr / minmax(0, 1fr) 320px; }
  .ac__head { grid-area: head; }
  .ac__waiting { grid-area: waiting; }
  .ac__tabs { grid-area: feed; }
  .ac__pulse { grid-area: pulse; align-self: start; }
}
/* The menus are beside the tabs, not under them. */
@media (min-width: 40rem) {
  .ac__tabs { position: relative; }
  .ac__tabs :deep(.af__filters) { position: absolute; top: 3px; right: 0; margin: 0; }
}
</style>
