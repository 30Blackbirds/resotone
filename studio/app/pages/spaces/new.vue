<script setup lang="ts">
// "Create your Space". A space = a tenant: creating one mints a fresh UUID (a
// client-supplied tenant id) and RLS isolates its content, so no backend call is
// needed. In a production Studio this becomes creating an auth org instead.
import { GTIcon } from '@grundtone/vue'

const { t } = useT()
const { create, enter } = useSpaces()

const name = ref('')
const busy = ref(false)

async function submit() {
  if (!name.value.trim() || busy.value) return
  busy.value = true
  const s = create(name.value)
  enter(s.id)
  navigateTo('/content')
}
</script>

<template>
  <div class="ns">
    <NuxtLink to="/" class="ns__back"><GTIcon name="arrow-left" size="sm" /> {{ t('Back to Spaces') }}</NuxtLink>
    <div class="ns__inner">
      <h1>{{ t('Create your Space') }}</h1>
      <p class="ns__sub">
        {{ t('A space is where you manage all content, components and configuration for one project, such as a blog, a course catalog or a website.') }}
      </p>

      <div class="ns__illustration">
        <div class="ns__card">
          <div class="ns__cardhead">{{ t('Space') }}</div>
          <div class="ns__avatars">
            <span v-for="i in 4" :key="i" class="ns__av" :style="{ opacity: 1 - i * 0.15 }" />
            <span class="ns__avmore">+3</span>
          </div>
          <div class="ns__bars"><span /><span /></div>
        </div>
      </div>

      <label class="rz-field__label" for="space-name">{{ t('Space name') }}<span class="gt-input-label__required" aria-hidden="true" /></label>
      <input
        id="space-name"
        v-model="name"
        class="rz-input"
        required
        :placeholder="t('My new space')"
        @keydown.enter="submit"
      />

      <button class="rz-btn rz-btn--primary ns__cta" :disabled="!name.trim() || busy" @click="submit">
        {{ t('Create Space') }}
      </button>
      <p class="rz-field__hint" style="margin-top: 10px">
        {{ t('The space gets its own isolated content tenant (RLS) and starts with all content types active. Adjust the profile under Settings.') }}
      </p>
    </div>
  </div>
</template>

<style scoped>
.ns__back {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-family: var(--rz-font-mono);
  font-size: 11.5px;
  color: var(--rz-text-muted);
}
.ns__inner {
  max-width: 480px;
  margin: 5vh auto 0;
  text-align: center;
}
.ns__inner h1 {
  font-size: 28px;
  font-weight: 600;
  margin: 0 0 8px;
}
.ns__sub {
  color: var(--rz-text-muted);
  font-size: 14px;
  line-height: 1.55;
  margin: 0 0 26px;
}
.ns__illustration {
  background: linear-gradient(135deg, color-mix(in srgb, var(--rz-accent) 18%, var(--rz-surface)), color-mix(in srgb, var(--rz-selection) 22%, var(--rz-surface)));
  border-radius: 14px;
  padding: 26px;
  margin-bottom: 26px;
  display: flex;
  justify-content: center;
}
.ns__card {
  background: var(--rz-raised);
  border-radius: 10px;
  box-shadow: var(--rz-shadow-md);
  padding: 14px 16px;
  width: 240px;
  text-align: left;
}
.ns__cardhead {
  font-weight: 600;
  font-size: 14px;
  margin-bottom: 12px;
}
.ns__avatars {
  display: flex;
  align-items: center;
  margin-bottom: 12px;
}
.ns__av {
  width: 22px;
  height: 22px;
  border-radius: 999px;
  background: var(--rz-selection);
  border: 2px solid var(--rz-raised);
  margin-right: -6px;
}
.ns__avmore {
  font-size: 10px;
  color: var(--rz-text-muted);
  margin-left: 10px;
}
.ns__bars {
  display: flex;
  gap: 8px;
}
.ns__bars span {
  height: 8px;
  border-radius: 999px;
  background: var(--rz-surface-2);
  flex: 1;
}
.rz-field__label {
  display: block;
  text-align: left;
  margin-bottom: 6px;
}
.ns__cta {
  width: 100%;
  margin-top: 14px;
  padding: 11px;
}
</style>
