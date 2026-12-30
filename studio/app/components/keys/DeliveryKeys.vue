<script setup lang="ts">
// A project's read-only keys for the delivery API (US-R336, US-R337): the keys
// that work, masked, and the ways to make and revoke one.
import { GTButton, GTEmptyState, GTIcon, GTStack, GTTable, useToast } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import NewDeliveryKeyDialog from '~/components/keys/NewDeliveryKeyDialog.vue'
import type { ApiKey } from '~/composables/useResonans'
import { accessLabel, keyRefusal } from '~/utils/apiKeys'

const props = defineProps<{ keys: ApiKey[] }>()
const emit = defineEmits<{ changed: [] }>()
const { t, date } = useT()
const toast = useToast()

const columns = computed(() => [
  { key: 'name', label: t('Name') },
  { key: 'access', label: t('Access') },
  { key: 'masked', label: t('Key') },
  { key: 'used', label: t('Last used') },
  { key: 'expires', label: t('Expires') },
  { key: 'actions', label: t('Actions'), labelHidden: true },
])
function expires(k: ApiKey) {
  if (!k.expiresAt) return t('Never')
  const on = date(k.expiresAt)
  return new Date(k.expiresAt).getTime() <= Date.now() ? t('Expired {date}', { date: on }) : on
}
const rows = computed(() =>
  props.keys.map((k) => ({
    id: k.id,
    name: k.name,
    access: accessLabel(t, k.access),
    masked: k.masked,
    used: k.lastUsedAt ? date(k.lastUsedAt) : t('Never'),
    expires: expires(k),
  })),
)

const creating = ref(false)
const confirm = reactive({ open: false, id: '', name: '', busy: false })
const ask = (row: Record<string, unknown>) =>
  Object.assign(confirm, { open: true, id: String(row.id), name: String(row.name), busy: false })

async function revoke() {
  confirm.busy = true
  try {
    const revoked = await useResonans().revokeApiKey(confirm.id)
    track('apikey.revoked', { access: revoked.access ?? '' })
    toast.success(t('Key revoked'))
    emit('changed')
  } catch (e) {
    toast.error(keyRefusal(t, e))
  } finally {
    confirm.open = false
    confirm.busy = false
  }
}
</script>

<template>
  <GTStack as="section" aria-labelledby="delivery-keys">
    <div>
      <h3 id="delivery-keys" class="dk__title">{{ t('Read-only keys for the delivery API') }}</h3>
      <p class="dk__lede">{{ t('A site reads this project\'s content with one, and can change nothing.') }}</p>
    </div>

    <div class="rz-tablebox">
      <GTEmptyState v-if="!rows.length" :heading-level="4" :title="t('No keys yet')" :text="t('Create one so your site can read content')" />
      <GTTable v-else :columns="columns" :rows="rows" :caption="t('Read-only keys for the delivery API')" variant="borderless" density="compact" responsive>
        <template #cell-masked="{ value }"><code>{{ value }}</code></template>
        <template #cell-actions="{ row }">
          <GTButton variant="outlined" size="sm" :aria-label="t('Revoke {name}', { name: String(row.name) })" @click="ask(row)">{{ t('Revoke') }}</GTButton>
        </template>
      </GTTable>
      <button type="button" class="rz-addrow" @click="creating = true"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('New key') }}</button>
    </div>

    <NewDeliveryKeyDialog v-model:open="creating" @created="emit('changed')" />
    <ConfirmDialog
      action="revoke_key"
      v-model:open="confirm.open"
      :title="t('Revoke {name}?', { name: confirm.name })"
      :message="t('Sites that use this key stop getting content at once. A revoked key cannot be brought back.')"
      :confirm-label="t('Revoke')"
      :cancel-label="t('Cancel')"
      :loading="confirm.busy"
      destructive
      @confirm="revoke"
    />
  </GTStack>
</template>

<style scoped>
.dk__title {
  margin: 0;
}
.dk__lede {
  margin: var(--space-xs) 0 0;
  color: var(--color-text-secondary);
}
</style>
