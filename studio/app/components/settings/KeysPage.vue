<script setup lang="ts">
// A project's API keys: first the read-only keys its sites read content with,
// then the keys for scripts and agents, which can read, edit or publish and
// never manage the space. A key is shown once, right after it is made: the
// server keeps only a hash, so it cannot be shown again.
import { GTAlert, GTButton, GTCopyBox, GTIcon, GTInput, GTSelect } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import DeliveryKeys from '~/components/keys/DeliveryKeys.vue'
import SettingsPage from '~/components/settings/SettingsPage.vue'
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
const role = ref<string>('viewer')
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
  <SettingsPage page="keys" :title="t('API keys')" :problem="error ? t('Could not load the keys: {message}', { message: keyRefusal(t, error) }) : ''">
    <DeliveryKeys :keys="deliveryKeys" @changed="refresh()" />

    <section class="keys" aria-labelledby="script-keys">
      <h3 id="script-keys" class="keys__title">{{ t('Keys for scripts and agents') }}</h3>
      <p class="rz-field__hint keys__text">{{ t('For build jobs and agents. A key can read, edit or publish, never manage the space.') }}</p>
      <GTCopyBox v-if="fresh" ref="box" :heading="t('Copy your new key now. It is shown only once.')" :value="fresh" v-bind="copyTexts(t)" />
      <p v-if="!scriptKeys.length" class="rz-field__hint keys__text">{{ t('No script keys yet.') }}</p>
      <div v-for="k in scriptKeys" :key="k.id" class="rz-row">
        <span class="rz-row__tile" aria-hidden="true">
          <GTIcon name="key" size="sm" />
        </span>
        <div class="rz-row__main">
          <span class="rz-row__name">{{ k.name }}</span>
          <span class="rz-row__detail">{{ detail(k) }}</span>
        </div>
        <GTButton v-if="!k.revokedAt" variant="outlined" size="sm" :aria-label="t('Revoke {name}', { name: k.name })" @click="revoking = { open: true, id: k.id, name: k.name }">{{ t('Revoke') }}</GTButton>
      </div>
      <form v-if="showForm" class="keys__form" @submit.prevent="create">
        <GTInput v-model="name" name="script-key-name" :label="t('Name')" required block :placeholder="t('Website build')" autocomplete="off" />
        <GTSelect v-model="role" name="script-key-role" placeholder="" :label="t('Access')" :options="ROLES.map((r) => ({ value: r, label: roleLabel(r) }))" />
        <GTButton type="submit" variant="primary">{{ t('Create') }}</GTButton>
      </form>
      <GTAlert v-if="msg" variant="error" role="alert">{{ msg }}</GTAlert>
      <button v-if="!showForm" type="button" class="rz-addrow" @click="showForm = true"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('New script key') }}</button>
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
  </SettingsPage>
</template>

<style scoped>
.keys {
  display: grid;
  gap: 12px;
  margin-top: 16px;
}
.keys__title {
  margin: 0;
}
.keys__text {
  margin: 0;
}
.keys__form {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 12px;
}
.keys__form > :first-child {
  flex: 1 1 220px;
}
</style>
