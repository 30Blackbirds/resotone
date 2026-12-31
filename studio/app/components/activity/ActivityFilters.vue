<script setup lang="ts">
// The menus that narrow the rows of ActivityFeed by member and by kind (US-R342),
// for the `controls` of the tabs over it.
import { GTSelect } from '@grundtone/vue'
import type { ActivityFilter } from '~/utils/activity/entries'
import type { Member } from '~/utils/editor/types'

const props = defineProps<{
  kinds: { value: string; label: string }[]
  /** Nobody leaves the menu of members out. */
  members: Member[]
}>()
const filter = defineModel<ActivityFilter>({ required: true })

const { t } = useT()
const memberOptions = computed(() => [{ value: '', label: t('All members') }, ...props.members.map((m) => ({ value: m.id, label: m.name }))])
const kindOptions = computed(() => [{ value: '', label: t('All kinds') }, ...props.kinds])

function choose(by: keyof ActivityFilter, value: string) {
  filter.value = { ...filter.value, [by]: value }
  track('activity.filtered', { by })
}
</script>

<template>
  <GTSelect v-if="members.length" :model-value="filter.member" size="sm" placeholder="" :aria-label="t('Member')" :options="memberOptions" @update:model-value="(v: string) => choose('member', v)" />
  <GTSelect :model-value="filter.kind" size="sm" placeholder="" :aria-label="t('Kind')" :options="kindOptions" @update:model-value="(v: string) => choose('kind', v)" />
</template>
