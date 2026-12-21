<script setup lang="ts">
// The Tags overlay's body (US-R259, R260, R263, R264). Creating, renaming and
// deleting tags needs admin; in development mode there is no role, so
// everything is offered. The window's title names the section, so the overlay
// leaves out its own heading.
import TagsOverlay from '~/components/taxonomy/TagsOverlay.vue'
import { atLeast } from '~/utils/workspace'

const ws = useWorkspace()
const canEdit = computed(() => !ws.role.value || atLeast(ws.role.value, 'admin'))
</script>

<template>
  <TagsOverlay :can-edit="canEdit" :heading="false" />
</template>
