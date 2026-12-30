<script setup lang="ts">
// Webhooks: where this space sends a request when its content changes. The
// signing secret and the header value are write-only: the server stores them
// encrypted and returns only whether one is set and the end of it.
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import { errorText } from '~/utils/errorText'
import { deliveryResult, emptyForm, formFrom, toInput, type WebhookDelivery, type WebhookForm, type WebhookTarget } from '~/utils/webhooks'

const { t, dateTime } = useT()
const ws = useWorkspace()
const { listWebhooks, createWebhook, updateWebhook, deleteWebhook, testWebhook, listWebhookDeliveries, getSettings } = useResonans()

const { data, error, refresh } = await useAsyncData('webhooks', () => listWebhooks())
const { data: profile } = await useAsyncData('webhooks-types', () => getSettings().catch(() => null))

const types = computed(() => {
  const p = profile.value
  if (!p) return []
  return p.enabledTypes?.length ? p.enabledTypes : p.allTypes
})
const targets = computed(() => data.value?.webhooks ?? [])
const allEvents = computed(() => data.value?.events ?? [])
const atLimit = computed(() => targets.value.length >= (data.value?.maxWebhooks ?? Infinity))

const form = ref<WebhookForm | null>(null)
const editing = computed(() => targets.value.find((w) => w.id === form.value?.id))
const msg = ref('')
const saving = ref(false)

const eventLabels = computed<Record<string, string>>(() => ({
  published: t('Published'),
  unpublished: t('Unpublished'),
  deleted: t('Deleted'),
  draft_saved: t('Draft saved'),
  test: t('Test'),
}))
const eventLabel = (e: string) => eventLabels.value[e] ?? e

const message = (e: unknown) => errorText(t, e)

function add() {
  form.value = emptyForm()
  msg.value = ''
}

function edit(w: WebhookTarget) {
  form.value = formFrom(w)
  msg.value = ''
}

function toggle(list: string[], value: string) {
  const i = list.indexOf(value)
  if (i >= 0) list.splice(i, 1)
  else list.push(value)
}

async function save() {
  const f = form.value
  if (!f || saving.value) return
  saving.value = true
  msg.value = ''
  try {
    if (f.id) await updateWebhook(f.id, toInput(f))
    else await createWebhook(toInput(f))
    form.value = null
    await refresh()
    msg.value = t('Saved')
  } catch (e) {
    msg.value = message(e)
  } finally {
    saving.value = false
  }
}

// The delivery log of one target at a time.
const logFor = ref('')
const log = ref<WebhookDelivery[]>([])
const logMsg = ref('')

async function showLog(w: WebhookTarget) {
  if (logFor.value === w.id) {
    logFor.value = ''
    return
  }
  logFor.value = w.id
  await loadLog()
}

// A test goes through the same queue as a real event, so its outcome arrives
// in the log a moment later: open the log, and read it again after the
// dispatcher has had time to send.
const testing = ref('')
async function sendTest(w: WebhookTarget) {
  if (testing.value) return
  testing.value = w.id
  msg.value = ''
  try {
    await testWebhook(w.id)
    logFor.value = w.id
    await loadLog()
    setTimeout(() => {
      if (logFor.value === w.id) loadLog()
    }, 2500)
  } catch (e) {
    msg.value = message(e)
  } finally {
    testing.value = ''
  }
}

async function loadLog() {
  logMsg.value = ''
  try {
    log.value = await listWebhookDeliveries(logFor.value)
  } catch (e) {
    log.value = []
    logMsg.value = message(e)
  }
}

const stateLabels = computed<Record<string, string>>(() => ({
  pending: t('Waiting'),
  succeeded: t('Delivered'),
  failed: t('Failed'),
}))

const deleting = ref({ open: false, id: '', name: '' })
async function remove() {
  const { id } = deleting.value
  deleting.value.open = false
  msg.value = ''
  try {
    await deleteWebhook(id)
    if (form.value?.id === id) form.value = null
    if (logFor.value === id) logFor.value = ''
    await refresh()
  } catch (e) {
    msg.value = message(e)
  }
}
</script>

<template>
  <div style="max-width: 720px">
    <SettingsTabs />
    <h2 style="margin: 0 0 6px">{{ t('Webhooks') }}</h2>
    <p class="rz-field__hint" style="margin: 0 0 18px">
      {{ t('A webhook sends a request to an address you choose when content is published, unpublished or deleted, for example to rebuild a site. It can also tell when a draft is saved.') }}
    </p>

    <p v-if="error" class="rz-field__hint" style="color: var(--rz-danger)">
      {{ t('Could not load webhooks. Only an administrator can manage them.') }}
      <OrganisationContacts v-if="ws.project.value && ws.org.value" :org-id="ws.org.value.id" />
    </p>

    <template v-else>
      <p v-if="data && !data.canStoreSecrets" class="rz-field__hint wh__note">
        {{ t('The server has no key for secrets (RESONANS_WEBHOOK_KEY), so a webhook cannot have a signing secret or a header value.') }}
      </p>

      <p v-if="!targets.length" class="rz-field__hint">{{ t('No webhooks yet.') }}</p>
      <div v-for="w in targets" :key="w.id" class="wh__row">
        <div style="flex: 1; min-width: 0">
          <strong>{{ w.name }}</strong>
          <span v-if="!w.enabled" class="wh__off">{{ t('Off') }}</span>
          <div class="wh__url">{{ w.url }}</div>
          <div class="rz-field__hint">
            {{ w.events.map(eventLabel).join(', ') }} ·
            {{ w.contentTypes.length ? w.contentTypes.join(', ') : t('All content types') }} ·
            {{ w.bodyMode === 'empty' ? t('Empty body') : w.bodyMode === 'github_dispatch' ? t('GitHub repository_dispatch') : t('JSON body') }}
            <template v-if="w.hasSecret"> · {{ t('Signed') }}</template>
          </div>
        </div>
        <button class="rz-btn rz-btn--sm" type="button" :disabled="testing === w.id" @click="sendTest(w)">{{ t('Send test') }}</button>
        <button class="rz-btn rz-btn--sm" type="button" @click="showLog(w)">{{ t('Log') }}</button>
        <button class="rz-btn rz-btn--sm" type="button" @click="edit(w)">{{ t('Edit') }}</button>
        <button class="rz-btn rz-btn--sm" type="button" @click="deleting = { open: true, id: w.id, name: w.name }">{{ t('Delete') }}</button>
        <div v-if="logFor === w.id" class="wh__log">
          <div style="display: flex; gap: 10px; align-items: center; margin-bottom: 6px">
            <strong>{{ t('Delivery log') }}</strong>
            <button class="rz-btn rz-btn--sm" type="button" @click="loadLog">{{ t('Refresh') }}</button>
            <span class="rz-field__hint">{{ logMsg }}</span>
          </div>
          <p v-if="!log.length" class="rz-field__hint">{{ t('Nothing has been sent to this webhook yet.') }}</p>
          <table v-else class="wh__table">
            <thead>
              <tr>
                <th>{{ t('When') }}</th>
                <th>{{ t('Event') }}</th>
                <th>{{ t('Document') }}</th>
                <th>{{ t('State') }}</th>
                <th>{{ t('Attempts') }}</th>
                <th>{{ t('Result') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="d in log" :key="d.id">
                <td>{{ dateTime(d.event.occurredAt) }}</td>
                <td>{{ eventLabel(d.event.type) }}</td>
                <td>{{ d.event.contentType }} {{ d.event.slug }}</td>
                <td>
                  {{ stateLabels[d.state] ?? d.state }}
                  <span v-if="d.state === 'pending' && d.attempts > 0" class="rz-field__hint">
                    {{ t('next try {time}', { time: dateTime(d.nextAttemptAt) }) }}
                  </span>
                </td>
                <td>{{ d.attempts }}</td>
                <td>{{ deliveryResult(d) }}</td>
              </tr>
            </tbody>
          </table>
          <p class="rz-field__hint">{{ t('The last 50 rows. Rows are kept for 30 days.') }}</p>
        </div>
      </div>

      <div style="display: flex; gap: 10px; align-items: center; margin-top: 14px">
        <button v-if="!form" class="rz-btn rz-btn--primary" type="button" :disabled="atLimit" @click="add">
          {{ t('Add webhook') }}
        </button>
        <span v-if="atLimit && !form" class="rz-field__hint">{{ t('This space has the maximum number of webhooks.') }}</span>
        <span v-if="!form" class="rz-field__hint">{{ msg }}</span>
      </div>

      <form v-if="form" class="wh__form" @submit.prevent="save">
        <h2 style="margin: 0 0 12px; font-size: 18px">{{ form.id ? t('Edit webhook') : t('New webhook') }}</h2>

        <label class="rz-field__label" for="wh-name">{{ t('Name') }}<span class="gt-input-label__required" aria-hidden="true" /></label>
        <input id="wh-name" v-model="form.name" class="rz-input" maxlength="100" required />

        <label class="rz-field__label" for="wh-url">{{ t('Address') }}<span class="gt-input-label__required" aria-hidden="true" /></label>
        <input id="wh-url" v-model="form.url" class="rz-input" placeholder="https://" spellcheck="false" required />
        <p class="rz-field__hint">{{ t('https only. Some deploy hooks carry their token in the address, so treat it as a secret.') }}</p>

        <label class="wh__check"><input v-model="form.enabled" type="checkbox" /> {{ t('Enabled') }}</label>

        <div class="rz-field__label">{{ t('Events') }}</div>
        <label v-for="e in allEvents" :key="e" class="wh__check">
          <input type="checkbox" :checked="form.events.includes(e)" @change="toggle(form.events, e)" /> {{ eventLabel(e) }}
        </label>

        <div class="rz-field__label">{{ t('Content types') }}</div>
        <p class="rz-field__hint">{{ t('None selected means every content type.') }}</p>
        <label v-for="c in types" :key="c" class="wh__check">
          <input type="checkbox" :checked="form.contentTypes.includes(c)" @change="toggle(form.contentTypes, c)" /> {{ c }}
        </label>

        <label class="rz-field__label" for="wh-body">{{ t('Request body') }}</label>
        <select id="wh-body" v-model="form.bodyMode" class="rz-select">
          <option value="json">{{ t('JSON: what changed, without the content') }}</option>
          <option value="empty">{{ t('Empty, for deploy hooks that ignore the body') }}</option>
          <option value="github_dispatch">{{ t('GitHub repository_dispatch') }}</option>
        </select>

        <label class="rz-field__label" for="wh-secret">{{ t('Signing secret') }}</label>
        <input
          id="wh-secret"
          v-model="form.secret"
          class="rz-input"
          type="password"
          autocomplete="new-password"
          :disabled="form.removeSecret || !data?.canStoreSecrets"
          :placeholder="editing?.hasSecret ? t('Stored {hint}. Leave empty to keep it.', { hint: editing.secretHint }) : t('Optional, at least 16 characters')"
        />
        <p class="rz-field__hint">{{ t('Used to sign each request so the receiver can check where it came from. It is not shown again after saving.') }}</p>
        <label v-if="editing?.hasSecret" class="wh__check">
          <input v-model="form.removeSecret" type="checkbox" /> {{ t('Remove the stored secret') }}
        </label>

        <label class="rz-field__label" for="wh-hname">{{ t('Extra header name') }}</label>
        <input id="wh-hname" v-model="form.headerName" class="rz-input" placeholder="Authorization" spellcheck="false" :disabled="!data?.canStoreSecrets" />
        <label class="rz-field__label" for="wh-hvalue">{{ t('Extra header value') }}</label>
        <input
          id="wh-hvalue"
          v-model="form.headerValue"
          class="rz-input"
          type="password"
          autocomplete="new-password"
          :disabled="!data?.canStoreSecrets"
          :placeholder="editing?.headerName ? t('Stored {hint}. Leave empty to keep it.', { hint: editing.headerHint }) : ''"
        />
        <p class="rz-field__hint">{{ t('For hooks that need a token in a header. The value is not shown again after saving. Clear the name to remove the header.') }}</p>

        <div style="display: flex; gap: 10px; align-items: center; margin-top: 14px">
          <button class="rz-btn rz-btn--primary" type="submit" :disabled="saving">{{ t('Save webhook') }}</button>
          <button class="rz-btn" type="button" @click="form = null">{{ t('Cancel') }}</button>
          <span class="rz-field__hint">{{ msg }}</span>
        </div>
      </form>
    </template>

    <ConfirmDialog
      v-model:open="deleting.open"
      action="delete_webhook"
      :title="t('Delete the webhook {name}?', { name: deleting.name })"
      :message="t('Nothing more is sent to it.')"
      :confirm-label="t('Delete')"
      :cancel-label="t('Cancel')"
      destructive
      @confirm="remove"
    />
  </div>
</template>

<style scoped>
.wh__row {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
  padding: 12px 14px;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-md);
  background: var(--rz-surface);
  margin-bottom: 10px;
}
.wh__log {
  flex-basis: 100%;
  border-top: 1px solid var(--rz-border);
  padding-top: 10px;
  overflow-x: auto;
}
.wh__table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12.5px;
}
.wh__table th,
.wh__table td {
  text-align: left;
  padding: 4px 8px 4px 0;
  vertical-align: top;
}
.wh__url {
  font-family: var(--rz-font-mono);
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wh__off {
  margin-left: 8px;
  font-size: 11px;
  padding: 1px 7px;
  border: 1px solid var(--rz-border);
  border-radius: 999px;
}
.wh__note {
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-md);
  padding: 8px 12px;
}
.wh__form {
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-md);
  background: var(--rz-surface);
  padding: 16px 18px;
  margin-top: 16px;
}
.wh__form .rz-field__label {
  display: block;
  margin-top: 14px;
}
.wh__check {
  display: flex;
  gap: 8px;
  align-items: center;
  padding: 4px 0;
  cursor: pointer;
}
.rz-btn--sm {
  font-size: 11.5px;
  padding: 3px 9px;
}
</style>
