<script setup lang="ts">
// The Lists overlay's body (US-R250-R258). Changing lists needs admin
// (US-R264); in development mode there is no role, so everything is offered.
// The server decides in the end. The window's title names the section, so the
// overlay leaves out its own heading.
import ListsOverlay from '~/components/taxonomy/ListsOverlay.vue'
import { atLeast } from '~/utils/workspace'

const route = useRoute()
const ws = useWorkspace()
const { locale } = useT()
const canEdit = computed(() => !ws.role.value || atLeast(ws.role.value, 'admin'))
</script>

<template>
  <ListsOverlay :can-edit="canEdit" :heading="false" :locale="locale" :first="String(route.query.tab ?? '')" />
</template>
