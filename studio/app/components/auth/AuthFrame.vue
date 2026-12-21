<script setup lang="ts">
// The page every sign-in screen sits on: grundtone's window card, centred,
// with the screen's heading and lead above its content. The title bar names
// Resotone, as in the design prototype.
import { GTCard } from '@grundtone/vue'

const props = defineProps<{ heading: string; lead?: string }>()
useHead({ title: () => props.heading })
</script>

<template>
  <div class="af">
    <GTCard variant="window" title="Resotone" :aria-label="heading" class="af__win">
      <h1 class="af__h">{{ heading }}</h1>
      <p v-if="lead" class="af__lead">{{ lead }}</p>
      <slot />
      <template v-if="$slots.foot" #footer>
        <div class="af__foot"><slot name="foot" /></div>
      </template>
    </GTCard>
  </div>
</template>

<style scoped>
.af {
  display: grid;
  place-items: center;
  min-height: 100vh;
  padding: 32px 16px;
  background: var(--rz-bg-subtle);
  font-family: var(--rz-font);
  color: var(--rz-text);
}
.af__win {
  width: 100%;
  max-width: 400px;
}
.af__h {
  margin: 0 0 4px;
  color: var(--rz-text);
  font-family: var(--rz-font-display);
  font-size: 24px;
  font-weight: 600;
  line-height: 1.2;
}
.af__lead {
  margin: 0 0 16px;
  color: var(--rz-text-muted);
}
.af__foot {
  color: var(--rz-text-muted);
  font-size: 13px;
  text-align: center;
}
</style>
