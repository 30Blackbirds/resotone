<script setup lang="ts">
// A project's API keys: first the read-only keys its sites read content with,
// then the keys for scripts and agents, which can read, edit or publish and
// never manage the space. A key is shown once, right after it is made: the
// server keeps only a hash, so it cannot be shown again.
import { GTCopyBox, GTIcon } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import DeliveryKeys from '~/components/keys/DeliveryKeys.vue'
import SettingsTabs from '~/components/SettingsTabs.vue'
import type { ApiKey } from '~/composables/useResonans'
import { keyRefusal } from '~/utils/apiKeys'
import { copyTexts } from '~/utils/grundtoneTexts'

const { t, date } = useT()
const { listApiKeys, createApiKey, revokeApiKey } = useResonans()
const { data: keys, error, refresh } = await useAsyncData('tokens', () => listApiKeys())
// A revoked delivery key leaves the list; a revoked key for scripts stays in its own.
const deliveryKeys = computed(() => (keys.value ?? []).filter((k) => k.access && !k.revokedAt))
const scriptKeys = computed(() => (keys.value ?? []).filter((k) => !k.access))

const ROLES = ['viewer', 'editor', 'publisher'] as const
const roleLabel = (role: string) =>
  ({ viewer: t('Can read'), editor: t('Can edit'), publisher: t('Can publish') })[role] ?? role

function detail(k: ApiKey) {
  const parts = [roleLabel(k.role ?? '')]
  if (k.revokedAt) parts.push(t('revoked {date}', { date: date(k.revokedAt) }))
  else if (k.lastUsedAt) parts.push(t('last used {date}', { date: date(k.lastUsedAt) }))
  else parts.push(t('never used'))
  if (k.expiresAt && !k.revokedAt) parts.push(t('expires {date}', { date: date(k.expiresAt) }))
  if (k.creatorFormerMember) parts.push(t('made by a former member'))
  else if (k.creatorName) parts.push(t('made by {name}', { name: k.creatorName }))
  return parts.join(' · ')
}

const showForm = ref(false)
const name = ref('')
const role = ref<(typeof ROLES)[number]>('viewer')
const fresh = ref('')
const box = useTemplateRef<InstanceType<typeof GTCopyBox>>('box')
const msg = ref('')

async function create() {
  msg.value = ''
  if (!name.value.trim()) return
  try {
    const k = await createApiKey({ name: name.value.trim(), role: role.value })
    fresh.value = k.key
    name.value = ''
    showForm.value = false
    await refresh()
    box.value?.focus()
  } catch (e) {
    msg.value = keyRefusal(t, e)
  }
}

const revoking = ref({ open: false, id: '', name: '' })
async function revoke() {
  revoking.value.open = false
  msg.value = ''
  try {
    await revokeApiKey(revoking.value.id)
    await refresh()
  } catch (e) {
    msg.value = keyRefusal(t, e)
  }
}
</script>

<template>
  <div class="keys">
    <SettingsTabs />

    <p v-if="error" class="rz-field__hint" style="color: var(--rz-danger)">
      {{ t('Could not load the keys: {message}', { message: keyRefusal(t, error) }) }}
    </p>
    <DeliveryKeys v-else :keys="deliveryKeys" @changed="refresh()" />

    <section v-if="!error" class="keys__scripts">
      <GTCopyBox v-if="fresh" ref="box" class="keys__fresh" :heading="t('Copy your new key now. It is shown only once.')" :value="fresh" v-bind="copyTexts(t)" />
      <div class="rz-sechead">
        <h2>{{ t('Keys for scripts and agents') }}</h2>
        <button type="button" class="rz-btn rz-btn--primary" @click="showForm = !showForm">{{ t('New script key') }}</button>
      </div>
      <form v-if="showForm" class="rz-row" style="align-items: flex-end" @submit.prevent="create">
        <label class="rz-row__main" style="gap: 4px">
          <span class="rz-field__hint">{{ t('Name') }}<span class="gt-input-label__required" aria-hidden="true" /></span>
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
      <p v-if="!scriptKeys.length" class="rz-field__hint">{{ t('No script keys yet.') }}</p>
      <div v-for="k in scriptKeys" :key="k.id" class="rz-row" :style="k.revokedAt ? 'opacity: 0.6' : ''">
        <span class="rz-row__tile" aria-hidden="true">
          <GTIcon name="key" size="sm" />
        </span>
        <div class="rz-row__main">
          <span class="rz-row__name">{{ k.name }}</span>
          <span class="rz-row__detail">{{ detail(k) }}</span>
        </div>
        <button v-if="!k.revokedAt" type="button" class="rz-btn rz-btn--revoke" @click="revoking = { open: true, id: k.id, name: k.name }">{{ t('Revoke') }}</button>
      </div>
      <p class="rz-field__hint" style="margin-top: 16px">
        {{ t('For build jobs and agents. A key can read, edit or publish, never manage the space.') }}
      </p>
    </section>

    <ConfirmDialog
      v-model:open="revoking.open"
      action="revoke_key"
      :title="t('Revoke {name}?', { name: revoking.name })"
      :message="t('Anything using it stops working right away.')"
      :confirm-label="t('Revoke')"
      :cancel-label="t('Cancel')"
      destructive
      @confirm="revoke"
    />
  </div>
</template>

<style scoped>
.keys {
  max-width: 860px;
}
.keys__fresh {
  margin-bottom: 28px;
}
.keys__scripts {
  margin-top: var(--space-2xl);
}
</style>
