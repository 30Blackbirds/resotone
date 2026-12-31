<script setup lang="ts">
// Webhooks (US-R330-R335): where this project sends a request when its content
// changes, how the last call went, and a build by hand. An address can carry a
// token, so a row shows only its host. A Publisher gets WebhookRunsPage.
import { GTAlert, GTButton, GTEmptyState, GTIcon, GTOverflowMenu, GTTable, useToast } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import SettingsPage from '~/components/settings/SettingsPage.vue'
import LogDialog from '~/components/webhooks/LogDialog.vue'
import SecretDialog from '~/components/webhooks/SecretDialog.vue'
import WebhookDialog from '~/components/webhooks/WebhookDialog.vue'
import { useWebhookCalls } from '~/composables/useWebhookCalls'
import { errorText } from '~/utils/errorText'
import { eventLabel, formFrom, hostOf, kindLabel, lastCallLine, toInput, type WebhookCall, type WebhookTarget, type WebhookWithSecret } from '~/utils/webhooks'

const { t, ago } = useT()
const toast = useToast()
const api = useResonans()

const { data, error, refresh } = await useAsyncData('webhooks', () => api.listWebhooks())
const { data: profile } = await useAsyncData('webhooks-types', () => api.getSettings().catch(() => null))
const types = computed(() => (profile.value?.enabledTypes?.length ? profile.value.enabledTypes : (profile.value?.allTypes ?? [])))
const targets = computed(() => data.value?.webhooks ?? [])
const atLimit = computed(() => targets.value.length >= (data.value?.maxWebhooks ?? Infinity))

const columns = computed(() => [
  { key: 'name', label: t('Name') },
  { key: 'kind', label: t('Kind') },
  { key: 'events', label: t('Events') },
  { key: 'call', label: t('Last call') },
  { key: 'actions', label: t('Actions'), labelHidden: true },
])
const rows = computed(() => targets.value.map((w) => ({ id: w.id, hook: w })))
const hook = (row: Record<string, unknown>) => row.hook as WebhookTarget
const events = (w: WebhookTarget) => {
  const said = w.events.map((e) => eventLabel(t, e)).join(', ')
  return said.slice(0, 1) + said.slice(1).toLocaleLowerCase()
}
const lamp = (call: WebhookCall) => lastCallLine(t, ago, call)
const signed = (w: WebhookTarget) => (w.bodyMode === 'empty' ? '' : w.hasSecret ? t('Secret set') : w.bodyMode === 'json' ? t('Not signed') : '')

// --- adding and changing ----------------------------------------------------------
const dialog = reactive({ open: false, id: '' })
const editing = computed(() => targets.value.find((w) => w.id === dialog.id))
// "Add a webhook" in Getting started opens the dialog too (US-R301).
const shell = useShell()
onMounted(() => {
  if (shell.newWebhook.value && !atLimit.value) Object.assign(dialog, { open: true, id: '' })
  shell.newWebhook.value = false
})
const secret = reactive({ name: '', value: '' })
async function saved(w: WebhookWithSecret) {
  toast.success(dialog.id ? t('Webhook saved') : t('Webhook added'))
  if (w.secret) Object.assign(secret, { name: w.name, value: w.secret })
  await refresh()
}

// --- calls by hand ------------------------------------------------------------------
const { busy, act, outcome, run } = useWebhookCalls<WebhookTarget>(() => targets.value, refresh, ({ name, lastCall }) =>
  lastCall!.state === 'succeeded' ? '' : lastCall!.status ? t('{name} answered {status}', { name, status: lastCall!.status }) : t('{name} did not answer', { name }),
)
async function retry(w: WebhookTarget) {
  if (!(await act(w, () => api.retryWebhook(w.id)))) return
  toast.success(w.bodyMode === 'empty' ? t('Build hook sent again') : t('Webhook sent again'))
  track('webhook.retried')
  await outcome(w)
}
async function test(w: WebhookTarget) {
  if (!(await act(w, () => api.testWebhook(w.id)))) return
  toast.success(t('Test sent'))
  await outcome(w)
}

// --- More -----------------------------------------------------------------------------
const log = ref<WebhookTarget>()
const asking = reactive({ open: false, what: 'delete' as 'delete' | 'secret', id: '', name: '' })
const menu = (w: WebhookTarget) => [
  { value: 'edit', label: t('Edit') },
  ...(w.lastCall?.state === 'failed' && w.enabled ? [{ value: 'retry', label: t('Retry') }] : []),
  ...(w.bodyMode !== 'empty' && w.enabled ? [{ value: 'test', label: t('Send a test') }] : []),
  { value: 'log', label: t('Show calls') },
  ...(w.bodyMode === 'json' && data.value?.canStoreSecrets ? [{ value: 'secret', label: t('New secret') }] : []),
  { value: 'toggle', label: w.enabled ? t('Disable') : t('Enable') },
  { value: 'delete', label: t('Delete'), danger: true },
]
function onMenu(w: WebhookTarget, id: string) {
  const actions: Record<string, () => unknown> = {
    edit: () => Object.assign(dialog, { open: true, id: w.id }),
    retry: () => retry(w),
    test: () => test(w),
    log: () => (log.value = w),
    toggle: () => toggle(w),
    secret: () => Object.assign(asking, { open: true, what: 'secret', id: w.id, name: w.name }),
    delete: () => Object.assign(asking, { open: true, what: 'delete', id: w.id, name: w.name }),
  }
  void actions[id]?.()
}
async function toggle(w: WebhookTarget) {
  if (!(await act(w, () => api.updateWebhook(w.id, toInput({ ...formFrom(w), enabled: !w.enabled }))))) return
  toast.success(t('Webhook saved'))
  await refresh()
}
async function confirmed() {
  const w = targets.value.find((x) => x.id === asking.id)
  asking.open = false
  if (!w) return
  if (asking.what === 'delete') {
    if (!(await act(w, () => api.deleteWebhook(w.id)))) return
    track('webhook.deleted')
    toast.success(t('Webhook deleted'))
    await refresh()
    return
  }
  await act(w, async () => {
    const made = await api.renewWebhookSecret(w.id)
    track('webhook.secret_renewed')
    Object.assign(secret, { name: w.name, value: made.secret })
  })
  await refresh()
}
</script>

<template>
  <SettingsPage
    page="webhooks"
    :title="t('Webhooks')"
    :lede="t('Resotone calls these addresses when content changes. Use a build hook to rebuild a static site, for example on Vercel')"
    :problem="error ? t('Could not load the webhooks: {message}', { message: errorText(t, error) }) : ''"
  >
    <div v-if="data" class="rz-tablebox">
      <GTEmptyState v-if="!targets.length" :title="t('No webhooks yet')" :text="t('Add one to rebuild a static site when content changes')" :heading-level="3" />
      <GTTable v-else :columns="columns" :rows="rows" :caption="t('Webhooks')" variant="borderless" density="compact" responsive>
        <template #cell-name="{ row }">
          <div class="wh__cell">
            {{ hook(row).name }}
            <span class="wh__detail">{{ hostOf(hook(row).url) }}</span>
          </div>
        </template>
        <template #cell-kind="{ row }">
          <div class="wh__cell">
            {{ kindLabel(t, hook(row).bodyMode) }}
            <span v-if="signed(hook(row))" class="wh__detail">{{ signed(hook(row)) }}</span>
          </div>
        </template>
        <template #cell-events="{ row }">{{ events(hook(row)) }}</template>
        <template #cell-call="{ row }">
          <span v-if="!hook(row).enabled">{{ t('Off') }}</span>
          <ShellStatusLamp v-else-if="hook(row).lastCall" v-bind="lamp(hook(row).lastCall!)" show-label />
          <span v-else class="wh__none">{{ t('No calls yet') }}</span>
        </template>
        <template #cell-actions="{ row }">
          <div class="wh__actions">
            <GTButton v-if="hook(row).bodyMode === 'empty' && hook(row).enabled" variant="outlined" size="sm" :loading="busy === hook(row).id" :aria-label="t('Run now: {name}', { name: hook(row).name })" @click="run(hook(row))">{{ t('Run now') }}</GTButton>
            <GTOverflowMenu :items="menu(hook(row))" align="right" :aria-label="t('More for {name}', { name: hook(row).name })" @select="onMenu(hook(row), $event.value ?? '')" />
          </div>
        </template>
      </GTTable>
      <button v-if="!atLimit" type="button" class="rz-addrow" @click="Object.assign(dialog, { open: true, id: '' })"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('Add webhook') }}</button>
    </div>
    <p v-if="atLimit" class="rz-field__hint">{{ t('This project has as many webhooks as it can have.') }}</p>
    <GTAlert variant="info">{{ t('Publishing several pages within a minute starts one build, not one per page') }}</GTAlert>

    <template v-if="data">
      <WebhookDialog v-model:open="dialog.open" :target="editing" :list="data" :types="types" @saved="saved" />
      <SecretDialog v-model="secret.value" :name="secret.name" />
      <LogDialog :target="log" @close="log = undefined" />
      <ConfirmDialog
        v-model:open="asking.open"
        :action="asking.what === 'delete' ? 'delete_webhook' : 'new_secret'"
        :title="asking.what === 'delete' ? t('Delete {name}?', { name: asking.name }) : t('Make a new secret for {name}?', { name: asking.name })"
        :message="asking.what === 'delete' ? t('Its calls stop at once, also those that wait to be sent.') : t('The old secret stops working at once. Your receiver refuses the calls until it has the new one.')"
        :confirm-label="asking.what === 'delete' ? t('Delete') : t('Make a new secret')"
        :cancel-label="t('Cancel')"
        :destructive="asking.what === 'delete'"
        @confirm="confirmed"
      />
    </template>
  </SettingsPage>
</template>

<style scoped>
.wh__cell {
  min-width: 0;
  overflow-wrap: anywhere;
}
.wh__detail {
  display: block;
  color: var(--rz-text-muted);
  font-size: 13px;
}
.wh__none {
  color: var(--rz-text-muted);
}
.wh__actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
}
</style>
