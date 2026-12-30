<script setup lang="ts">
// Webhooks for a Publisher (US-R333): which there are, whether the last call
// worked, and a build by hand. The server tells them nothing more of one.
import { GTButton, GTEmptyState, GTTable } from '@grundtone/vue'
import SettingsPage from '~/components/settings/SettingsPage.vue'
import { useWebhookCalls } from '~/composables/useWebhookCalls'
import { errorText } from '~/utils/errorText'
import type { WebhookStatus } from '~/utils/webhooks'

const { t, ago } = useT()
const { data, error, refresh } = await useAsyncData('webhook-status', () => useResonans().webhookStatus())
const all = computed(() => data.value ?? [])
const { busy, run } = useWebhookCalls<WebhookStatus>(() => all.value, refresh, (w) => (w.lastCall!.succeeded ? '' : t('The call to {name} failed', { name: w.name })))

const columns = computed(() => [
  { key: 'name', label: t('Name') },
  { key: 'call', label: t('Last call') },
  { key: 'actions', label: t('Actions'), labelHidden: true },
])
const rows = computed(() => all.value.map((w) => ({ id: w.id, hook: w })))
const hook = (row: Record<string, unknown>) => row.hook as WebhookStatus
</script>

<template>
  <SettingsPage
    page="webhooks"
    :title="t('Webhooks')"
    :lede="t('Run now builds the site again with what is published')"
    :problem="error ? t('Could not load the webhooks: {message}', { message: errorText(t, error) }) : ''"
  >
    <div v-if="data" class="rz-tablebox">
      <GTEmptyState v-if="!all.length" :title="t('No webhooks yet')" :text="t('An Admin or a Developer can add one.')" :heading-level="3" />
      <GTTable v-else :columns="columns" :rows="rows" :caption="t('Webhooks')" variant="borderless" density="compact" responsive>
        <template #cell-name="{ row }">{{ hook(row).name }}</template>
        <template #cell-call="{ row }">
          <ShellStatusLamp
            v-if="hook(row).lastCall"
            :state="hook(row).lastCall!.succeeded ? 'published' : 'failed'"
            :label="`${hook(row).lastCall!.succeeded ? t('It worked') : t('It failed')} · ${ago(hook(row).lastCall!.at)}`"
            show-label
          />
          <span v-else class="wr__none">{{ t('No calls yet') }}</span>
        </template>
        <template #cell-actions="{ row }">
          <GTButton v-if="hook(row).canRun" variant="outlined" size="sm" :loading="busy === hook(row).id" :aria-label="t('Run now: {name}', { name: hook(row).name })" @click="run(hook(row))">{{ t('Run now') }}</GTButton>
        </template>
      </GTTable>
    </div>
  </SettingsPage>
</template>

<style scoped>
.wr__none {
  color: var(--rz-text-muted);
}
</style>
