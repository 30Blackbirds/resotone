<script setup lang="ts">
// The status lamp, the redesign's signature: published is green, a draft is
// an empty lamp, changed since publishing is the accent, scheduled is an empty
// lamp with an ink centre, and a failed scheduled publish is a danger square.
// The shapes differ too, not only the colours. The word is there
// for a screen reader, as colour alone carries no meaning (WCAG 1.4.1).
//
// TODO(grundtone): GTStatusLamp, asked of the grundtone line lead
// (2026-12-20). Replace this with it when it ships.
import type { LampState } from '~/utils/shell'

defineProps<{ state: LampState; label?: string }>()
</script>

<template>
  <span class="rz-lamp" :class="`rz-lamp--${state}`" role="img" :aria-label="label || state" />
</template>

<style scoped>
.rz-lamp {
  display: inline-block;
  width: 8px;
  height: 8px;
  flex: none;
  border-radius: 50%;
  border: 1px solid color-mix(in srgb, var(--rz-text) 35%, transparent);
  background: var(--rz-surface);
}
.rz-lamp--published {
  background: var(--rz-success);
}
.rz-lamp--changed {
  background: var(--rz-accent);
}
.rz-lamp--scheduled {
  border-color: var(--rz-ink);
  background: radial-gradient(circle, var(--rz-ink) 0 1.5px, var(--rz-surface) 2px);
}
.rz-lamp--failed {
  border-color: var(--rz-danger);
  border-radius: 1px;
  background: var(--rz-danger);
}
</style>
