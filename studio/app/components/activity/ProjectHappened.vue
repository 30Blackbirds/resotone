<script setup lang="ts">
// Activity > What happened (US-R340 to US-R346): the rows, what waits for the
// signed-in person, and how much is published.
import { GTTabPanel, GTTabs } from '@grundtone/vue'
import ActivityFeed from '~/components/activity/ActivityFeed.vue'
import ActivityFilters from '~/components/activity/ActivityFilters.vue'
import MentionList from '~/components/activity/MentionList.vue'
import ProjectPulse from '~/components/activity/ProjectPulse.vue'
import WaitingList from '~/components/activity/WaitingList.vue'
import { useTimeZone } from '~/composables/useTimeZone'
import type { ActivityEntry, ActivityFilter, ActivityQuery } from '~/utils/activity/entries'
import { activityKinds, placeOf } from '~/utils/activity/project'
import type { Member } from '~/utils/editor/types'

const props = defineProps<{
  /** Whether the rows can be had as a file. */
  canExport: boolean
}>()

const { t } = useT()
const ws = useWorkspace()
const { editor } = useResonans()
const { zone, load: loadZone } = useTimeZone()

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

// Kept from tab to tab. An address can ask for one kind (?tab=).
const kinds = computed(() => activityKinds(t, ws.role.value))
const { tab } = useRoute().query
const filter = ref<ActivityFilter>({ member: '', kind: kinds.value.some((k) => k.value === tab) ? String(tab) : '' })
/** One's own rows have one member. */
const mine = computed(() => ({ member: '', kind: filter.value.kind }))
const members = ref<Member[]>([])
onMounted(async () => {
  void loadZone()
  members.value = await editor.members().catch(() => [])
})
const from = (scope: 'everyone' | 'mine') => ({
  load: (q: ActivityQuery) => editor.activity({ ...q, scope }),
  exportFile: props.canExport ? (q: ActivityQuery) => editor.exportActivity({ ...q, scope }) : undefined,
})
const feed = computed(() => ({
  zone: zone.value,
  placeOf: (e: ActivityEntry) => placeOf(e, ws.role.value),
  note: t('Each page keeps its full history in the editor'),
}))
</script>

<template>
  <div class="ah">
    <WaitingList class="ah__waiting" />
    <GTTabs :model-value="scope" class="ah__tabs rz-feedtabs" :tabs="scopes" variant="segment" fit :aria-label="t('What happened')" @update:model-value="choose">
      <template v-if="scope !== 'mentions'" #controls><ActivityFilters v-model="filter" :kinds="kinds" :members="scope === 'everyone' ? members : []" /></template>
      <GTTabPanel id="everyone"><ActivityFeed :filter="filter" v-bind="{ ...feed, ...from('everyone') }" /></GTTabPanel>
      <GTTabPanel id="mine"><ActivityFeed :filter="mine" v-bind="{ ...feed, ...from('mine') }" /></GTTabPanel>
      <GTTabPanel id="mentions"><MentionList /></GTTabPanel>
    </GTTabs>
    <ProjectPulse class="ah__pulse" />
  </div>
</template>

<style scoped>
.ah { display: grid; grid-template-columns: minmax(0, 1fr); gap: 24px; }
/* As high as what is in it: grundtone would share spare height between the tabs and the rows. */
.ah__tabs { align-self: start; }
/* What waits is first, and beside the rest where there is room for it. */
@media (min-width: 60rem) {
  .ah { grid-template: 'feed waiting' auto 'feed pulse' 1fr / minmax(0, 1fr) 320px; }
  .ah__waiting { grid-area: waiting; }
  .ah__tabs { grid-area: feed; }
  .ah__pulse { grid-area: pulse; align-self: start; }
}
</style>
