<script setup lang="ts">
// Access tokens for build jobs and agents. A token can read, edit or publish,
// never manage the space. The key is shown once, right after it is made: the
// server keeps only a hash, so it cannot be shown again.
import type { ApiKey } from '~/composables/useResonans'

const { t } = useT()
const { listApiKeys, createApiKey, revokeApiKey } = useResonans()
const { data: keys, error, refresh } = await useAsyncData('tokens', () => listApiKeys())

const ROLES = ['viewer', 'editor', 'publisher'] as const
const roleLabel = (role: string) =>
  ({ viewer: t('Can read'), editor: t('Can edit'), publisher: t('Can publish') })[role] ?? role

const fmt = (iso?: string) => (iso ? new Date(iso).toLocaleDateString() : '')
function detail(k: ApiKey) {
  const parts = [roleLabel(k.role)]
  if (k.revokedAt) parts.push(t('revoked {date}', { date: fmt(k.revokedAt) }))
  else if (k.lastUsedAt) parts.push(t('last used {date}', { date: fmt(k.lastUsedAt) }))
  else parts.push(t('never used'))
  if (k.expiresAt && !k.revokedAt) parts.push(t('expires {date}', { date: fmt(k.expiresAt) }))
  return parts.join(' · ')
}

const showForm = ref(false)
const name = ref('')
const role = ref<(typeof ROLES)[number]>('viewer')
const fresh = ref('')
const copied = ref(false)
const msg = ref('')

async function create() {
  msg.value = ''
  if (!name.value.trim()) return
  try {
    const k = await createApiKey({ name: name.value.trim(), role: role.value })
    fresh.value = k.key
    copied.value = false
    name.value = ''
    showForm.value = false
    await refresh()
  } catch (e) {
    msg.value = t('Error: {message}', { message: (e as Error).message })
  }
}

async function copy() {
  try {
    await navigator.clipboard.writeText(fresh.value)
    copied.value = true
  } catch {
    copied.value = false
  }
}

async function revoke(k: ApiKey) {
  if (!confirm(t('Revoke "{name}"? Anything using it stops working right away.', { name: k.name }))) return
  msg.value = ''
  try {
    await revokeApiKey(k.id)
    await refresh()
  } catch (e) {
    msg.value = t('Error: {message}', { message: (e as Error).message })
  }
}
</script>

<template>
  <div style="max-width: 680px">
    <SettingsTabs />

    <div v-if="fresh" class="rz-secret" role="status">
      <span class="rz-secret__head">{{ t('Copy your new token now. It is shown only once.') }}</span>
      <div style="display: flex; flex-wrap: wrap; gap: 8px; align-items: center">
        <code>{{ fresh }}</code>
        <button type="button" class="rz-btn rz-btn--gold" @click="copy">{{ copied ? t('Copied') : t('Copy') }}</button>
      </div>
    </div>

    <section>
      <div class="rz-sechead">
        <h2>{{ t('Access tokens') }}</h2>
        <button type="button" class="rz-btn rz-btn--primary" @click="showForm = !showForm">{{ t('New token') }}</button>
      </div>
      <form v-if="showForm" class="rz-row" style="align-items: flex-end" @submit.prevent="create">
        <label class="rz-row__main" style="gap: 4px">
          <span class="rz-field__hint">{{ t('Name') }}</span>
          <input v-model="name" class="rz-input" required :placeholder="t('Website build')">
        </label>
        <label style="display: flex; flex-direction: column; gap: 4px">
          <span class="rz-field__hint">{{ t('Access') }}</span>
          <select v-model="role" class="rz-select">
            <option v-for="r in ROLES" :key="r" :value="r">{{ roleLabel(r) }}</option>
          </select>
        </label>
        <button type="submit" class="rz-btn rz-btn--primary">{{ t('Create') }}</button>
      </form>
      <p v-if="msg" class="rz-field__hint" style="color: var(--rz-danger)">{{ msg }}</p>
      <p v-if="error" class="rz-field__hint" style="color: var(--rz-danger)">
        {{ t('Could not load tokens: {message}', { message: error.message }) }}
      </p>
      <p v-else-if="keys && !keys.length" class="rz-field__hint">{{ t('No tokens yet.') }}</p>
      <div v-for="k in keys || []" :key="k.id" class="rz-row" :style="k.revokedAt ? 'opacity: 0.6' : ''">
        <span class="rz-row__tile" aria-hidden="true">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M21 2l-2 2m-7.6 7.6a5.5 5.5 0 1 1-7.8 7.8 5.5 5.5 0 0 1 7.8-7.8zm0 0L15.5 7.5m0 0l3 3L22 7l-3-3m-3.5 3.5L19 4" /></svg>
        </span>
        <div class="rz-row__main">
          <span class="rz-row__name">{{ k.name }}</span>
          <span class="rz-row__detail">{{ detail(k) }}</span>
        </div>
        <button v-if="!k.revokedAt" type="button" class="rz-btn rz-btn--revoke" @click="revoke(k)">{{ t('Revoke') }}</button>
      </div>
    </section>
    <p class="rz-field__hint" style="margin-top: 16px">
      {{ t('For build jobs and agents. A token can read, edit or publish, never manage the space.') }}
    </p>
  </div>
</template>
