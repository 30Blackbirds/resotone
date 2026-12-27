<script setup lang="ts">
// A document's status lamp and its word, never colour alone (WCAG 1.4.1). The
// lamp itself is the shell's, so the tree, the header and ⌘K look the same.
import { lampFor, type Lamp } from '~/utils/editor/status'
import type { EditorStatus } from '~/utils/editor/types'

const props = defineProps<{
  status?: EditorStatus
  schedule?: { failedAt?: string } | string | null
  /** A lamp to show as it is (the legend), instead of a document's. */
  lamp?: Lamp
  size?: 'sm' | 'md'
  /** Only the lamp; its word is there for a screen reader. */
  dotOnly?: boolean
}>()
const { t } = useT()
const shown = computed(() => props.lamp ?? lampFor(t, props.status ?? 'draft', props.schedule))
</script>

<template>
  <span class="ed-lamp" :class="`ed-lamp--${size ?? 'sm'}`">
    <ShellStatusLamp :state="shown.state" :label="shown.label" :show-label="!dotOnly" />
  </span>
</template>

<style scoped>
.ed-lamp {
  display: inline-flex;
  white-space: nowrap;
  color: var(--rz-text-muted);
}
.ed-lamp--sm {
  font-size: 12px;
}
.ed-lamp--md {
  font-size: 14px;
}
</style>
