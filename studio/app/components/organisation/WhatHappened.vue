<script setup lang="ts">
// What happened in the organisation (US-R348), for its owners and admins: its
// projects, its people and itself. The rows are those of a project's Activity.
import ActivityFeed from '~/components/activity/ActivityFeed.vue'
import type { ActivityEntry, ActivityFilter, ActivityQuery } from '~/utils/activity/entries'
import type { WorkspaceOrg } from '~/utils/workspace'
import { ownZone } from '~/utils/zonedTime'

const props = defineProps<{ org: WorkspaceOrg; filter: ActivityFilter }>()
const { t } = useT()
const ws = useWorkspace()
const api = useOrganisations()
const timeZone = ownZone()

const load = (query: ActivityQuery) => api.activity(props.org.id, { ...query, timeZone })
/** A project has no address of its own: it is opened. */
function placeOf({ target }: ActivityEntry) {
  const project = target.type === 'project' && target.exists && props.org.projects.find((p) => p.id === target.id)
  return project ? () => void ws.openProject(project) : undefined
}
</script>

<template>
  <ActivityFeed class="wh" :load="load" :filter="filter" :zone="timeZone" :place-of="placeOf" :note="t('What happens inside a project is in its own Activity')" :heading-level="2" />
</template>

<style scoped>
/* No row here has an icon with a word in place of the initials. */
.wh {
  --activity-lead: 22px;
}
</style>
