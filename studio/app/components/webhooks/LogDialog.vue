<script setup lang="ts">
// The last 50 calls to one webhook, newest first.
import { GTAlert, GTButton, GTModal, GTTable } from '@grundtone/vue'
import { errorText } from '~/utils/errorText'
import { deliveryResult, eventLabel, type WebhookDelivery, type WebhookTarget } from '~/utils/webhooks'

const props = defineProps<{ /** Whose log it is; undefined while it is closed. */ target?: WebhookTarget }>()
const emit = defineEmits<{ close: [] }>()
const { t, dateTime } = useT()

const log = ref<WebhookDelivery[]>([])
const failed = ref('')
const loading = ref(false)
async function load() {
  const id = props.target?.id
  if (!id) return
  loading.value = true
  failed.value = ''
  try {
    log.value = await useResonans().listWebhookDeliveries(id)
  } catch (e) {
    log.value = []
    failed.value = errorText(t, e)
  } finally {
    loading.value = false
  }
}
watch(() => props.target?.id, () => {
  log.value = []
  void load()
}, { immediate: true })

const states = computed<Record<WebhookDelivery['state'], string>>(() => ({ pending: t('Waiting'), succeeded: t('Delivered'), failed: t('Failed') }))
const columns = computed(() => [
  { key: 'when', label: t('When') },
  { key: 'event', label: t('Event') },
  { key: 'what', label: t('Document') },
  { key: 'state', label: t('State') },
  { key: 'tries', label: t('Attempts') },
  { key: 'result', label: t('Result') },
])
const rows = computed(() =>
  log.value.map((d) => ({
    id: d.id,
    when: dateTime(d.event.occurredAt),
    event: eventLabel(t, d.event.type),
    what: (d.changes ?? 1) > 1 ? t('{n} changes', { n: d.changes! }) : `${d.event.contentType} ${d.event.slug}`.trim(),
    state: states.value[d.state] + (d.state === 'pending' && d.attempts ? ` (${t('next try {time}', { time: dateTime(d.nextAttemptAt) })})` : ''),
    tries: d.attempts,
    result: deliveryResult(d),
  })),
)
</script>

<template>
  <GTModal :open="!!target" size="lg" :title="t('Calls to {name}', { name: target?.name ?? '' })" @update:open="(v: boolean) => v || emit('close')">
    <GTAlert v-if="failed" variant="error" role="alert">{{ failed }}</GTAlert>
    <p v-else-if="!log.length" role="status">{{ loading ? t('Loading…') : t('Nothing has been sent to this webhook yet.') }}</p>
    <GTTable v-else :columns="columns" :rows="rows" :caption="t('Calls to {name}', { name: target?.name ?? '' })" variant="borderless" density="compact" responsive />
    <p class="rz-field__hint">{{ t('The last 50 rows. Rows are kept for 30 days.') }}</p>
    <template #footer>
      <GTButton variant="outlined" :loading="loading" @click="load">{{ t('Refresh') }}</GTButton>
      <GTButton variant="primary" @click="emit('close')">{{ t('Close') }}</GTButton>
    </template>
  </GTModal>
</template>
