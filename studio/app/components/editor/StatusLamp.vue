<script setup lang="ts">
// The status lamp: a coloured dot and the word, never colour alone.
import { GTBadge } from '@grundtone/vue'
import { lampFor } from '~/utils/editor/status'
import type { EditorStatus } from '~/utils/editor/types'

const props = defineProps<{ status: EditorStatus; schedule?: { failedAt?: string } | string | null; size?: 'sm' | 'md' }>()
const { t } = useT()
const lamp = computed(() => lampFor(props.status, props.schedule))
</script>

<template>
  <GTBadge :variant="lamp.variant" :size="size ?? 'sm'" dot>{{ t(lamp.label) }}</GTBadge>
</template>
