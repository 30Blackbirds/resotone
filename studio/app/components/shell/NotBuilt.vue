<script setup lang="ts">
// A section the shell names but Studio does not have yet: it says so, rather
// than opening an empty window or a dead menu item.
import { GTAlert } from '@grundtone/vue'

defineProps<{ section?: string }>()
const { t } = useT()
</script>

<template>
  <GTAlert variant="info">
    {{ t('{section} is not built yet. It comes in a later version of Resotone.', { section: section || '' }) }}
  </GTAlert>
</template>
