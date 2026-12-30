<script setup lang="ts">
// A field that takes its choices from a list, as a link to its settings.
import { GTButton } from '@grundtone/vue'
import { refName, type FieldRef } from '~/composables/useLists'

const props = defineProps<{ field: FieldRef }>()
const shell = useShell()
/** One inside a list of objects is set where that list is. */
const open = () => shell.openSection('components', { tab: props.field.component, field: props.field.field.split('.')[0] })
</script>

<template>
  <GTButton type="button" variant="link" size="sm" @click="open"><code>{{ refName(field) }}</code></GTButton>
</template>
