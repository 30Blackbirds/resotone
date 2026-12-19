<script setup lang="ts">
// A button that reads as a link ("Forgot password", "Send again"): an action
// on this screen, not a page to go to. With `to` it is a real link.
// TODO(grundtone): GTButton has no link variant; this is GTButton's unstyled
// variant with link styling. Replace it with the variant once it exists.
import { GTButton } from '@grundtone/vue'

defineProps<{ to?: string; disabled?: boolean }>()
defineEmits<{ click: [] }>()
</script>

<template>
  <NuxtLink v-if="to" :to="to" class="lb">
    <slot />
  </NuxtLink>
  <GTButton v-else variant="unstyled" class="lb" :disabled="disabled" @click="$emit('click')">
    <slot />
  </GTButton>
</template>

<style scoped>
.lb {
  display: inline;
  padding: 0;
  border: 0;
  background: none;
  color: var(--rz-primary-dark);
  font: inherit;
  font-weight: 500;
  text-decoration: underline;
  text-underline-offset: 2px;
  cursor: pointer;
}
.lb:hover {
  color: var(--rz-primary);
}
.lb:disabled {
  color: var(--rz-text-muted);
  cursor: default;
}
</style>
