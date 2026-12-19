<script setup lang="ts">
// The window every sign-in screen sits in, as in the design prototype: a
// centred card with a striped title bar that says "R Resotone".
// TODO(grundtone): grundtone has no window frame; replace this with it once
// it does.
defineProps<{ heading: string; lead?: string }>()
</script>

<template>
  <div class="af">
    <section class="af__win" :aria-label="heading">
      <div class="af__bar" aria-hidden="true">
        <span class="af__title"><span class="af__logo">R</span>Resotone</span>
      </div>
      <div class="af__body">
        <h1 class="af__h">{{ heading }}</h1>
        <p v-if="lead" class="af__lead">{{ lead }}</p>
        <slot />
        <div v-if="$slots.foot" class="af__foot"><slot name="foot" /></div>
      </div>
    </section>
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
  overflow: hidden;
  border: 1px solid var(--rz-navy);
  border-radius: var(--rz-radius);
  background: var(--rz-surface);
  box-shadow: 4px 4px 0 rgba(27, 26, 46, 0.14);
}
.af__bar {
  position: relative;
  height: 28px;
  border-bottom: 1px solid var(--rz-navy);
  background: repeating-linear-gradient(180deg, var(--rz-surface) 0 2px, var(--rz-border) 2px 3px);
}
.af__title {
  position: absolute;
  top: 50%;
  left: 50%;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 0 8px;
  transform: translate(-50%, -50%);
  background: var(--rz-surface);
  font-size: 13px;
  font-weight: 600;
}
.af__logo {
  display: grid;
  place-items: center;
  width: 16px;
  height: 16px;
  border-radius: 4px;
  background: var(--rz-navy);
  color: var(--rz-gold);
  font: 600 10px var(--rz-font-mono);
}
.af__body {
  padding: 24px;
}
.af__h {
  margin: 0 0 4px;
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
  margin-top: 16px;
  color: var(--rz-text-muted);
  font-size: 13px;
  text-align: center;
}
</style>
