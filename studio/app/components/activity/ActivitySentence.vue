<script setup lang="ts">
// What a row of Activity says, with what it is about in bold. A failed call is
// about the page it told of, when there is one.
import SaidText from '~/components/SaidText.vue'
import type { ActivityEntry } from '~/utils/activity/entries'
import { said } from '~/utils/activity/said'

const props = defineProps<{ entry: ActivityEntry }>()
const { t } = useT()
const s = computed(() => said(t, props.entry))
</script>

<template>
  <SaidText :text="s.text">
    <template #who>{{ s.who }}</template>
    <template #thing><component :is="entry.pages?.length ? 'span' : 'strong'">{{ s.thing }}</component></template>
    <template #page><strong>{{ s.page }}</strong></template>
  </SaidText>
</template>

<style scoped>
strong { font-weight: 600; }
</style>
