<script setup lang="ts">
// One key, drawn as a keycap. "mod" and "shift" are written as this platform
// writes them: ⌘ and ⇧ on a Mac, Ctrl and Shift elsewhere.
//
// TODO(grundtone): GTKbd, asked of the grundtone line lead (2026-12-20).
import { isMac, keyLabel } from '~/utils/shell'

defineProps<{ k: string; raised?: boolean }>()
const mac = typeof navigator !== 'undefined' && isMac(navigator.platform || navigator.userAgent)
</script>

<template>
  <kbd class="rz-kbd" :class="{ 'rz-kbd--raised': raised }">{{ keyLabel(k, mac) }}</kbd>
</template>

<style scoped>
.rz-kbd {
  display: inline-block;
  min-width: 20px;
  padding: 0 4px;
  border: 1px solid var(--rz-border-strong);
  border-radius: 4px;
  font: 11px/18px var(--rz-font-mono);
  text-align: center;
  color: var(--rz-text-muted);
  background: var(--rz-surface);
}
.rz-kbd--raised {
  min-width: 24px;
  padding: 0 6px;
  margin-left: 4px;
  border-color: var(--rz-ink);
  box-shadow: 0 2px 0 var(--rz-ink);
  color: var(--rz-text);
}
</style>
