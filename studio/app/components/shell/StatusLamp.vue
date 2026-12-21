<script setup lang="ts">
// The status lamp, the redesign's signature, on GTStatusLamp: published is
// green, a draft is an empty lamp, changed since publishing is the accent,
// scheduled is an empty lamp with an ink centre, and a failed scheduled
// publish is a danger square. The shapes differ too, not only the colours, and
// the word is always there for a screen reader (WCAG 1.4.1).
import { GTStatusLamp, type StatusLampState } from '@grundtone/vue'
import type { LampState } from '~/utils/shell'

defineProps<{ state: LampState; label?: string; /** Draw the word beside the lamp. */ showLabel?: boolean }>()

const STATES: Record<LampState, StatusLampState> = {
  published: 'ok',
  draft: 'idle',
  changed: 'warning',
  scheduled: 'busy',
  failed: 'error',
}
</script>

<template>
  <GTStatusLamp
    class="rz-lamp"
    :class="`rz-lamp--${state}`"
    size="sm"
    :state="STATES[state]"
    :label="label || state"
    :label-hidden="!showLabel"
    state-label=""
  />
</template>

<style scoped>
.rz-lamp {
  gap: 6px;
  font-size: inherit;
  color: inherit;
}
.rz-lamp :deep(.gt-status-lamp__dot) {
  width: 8px;
  height: 8px;
  border-color: color-mix(in srgb, var(--rz-text) 35%, transparent);
}
.rz-lamp--draft :deep(.gt-status-lamp__dot) {
  background: var(--rz-surface);
}
.rz-lamp--changed {
  --gt-status-lamp-color: var(--rz-accent);
}
/* TODO(grundtone): GTStatusLamp (3.9.0) has no scheduled state; reported 2026-12-21. */
.rz-lamp--scheduled :deep(.gt-status-lamp__dot) {
  border-color: var(--rz-ink);
  background: radial-gradient(circle, var(--rz-ink) 0 1.5px, var(--rz-surface) 2px);
}
.rz-lamp--failed :deep(.gt-status-lamp__dot) {
  border-color: var(--rz-danger);
  border-radius: 1px;
}
</style>
