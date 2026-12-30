<script setup lang="ts">
// Export (US-R318): starts one, says how far it is, and gives the archive to
// the Admin who asked for it. It is made on the server, so leaving the page and
// coming back shows where it is.
import { formatBytes } from '@grundtone/utils'
import { GTAlert, GTButton, GTIcon, GTMeter, useToast } from '@grundtone/vue'
import { errorCode } from '~/utils/shell'
import { errorText } from '~/utils/errorText'

const { t, date, locale } = useT()
const toast = useToast()
const api = useResonans()

const { data, error, refresh } = await useAsyncData('export', () => api.getExport())
const mine = computed(() => data.value?.export)
const running = computed(() => mine.value?.state === 'queued' || mine.value?.state === 'running')
/** Another Admin's: this person is told of it, and no more. */
const theirs = computed(() => !!data.value?.running && !running.value)
const ready = computed(() => (mine.value?.state === 'done' ? mine.value : null))
const failed = computed(() => !running.value && mine.value?.state === 'failed')
const why = computed(() =>
  mine.value?.errorCode === 'storage_full'
    ? t('There is no room left where files are kept. Tell the administrator of this installation.')
    : t('Nothing in the project is changed.'),
)

const follow = useFollow(async () => {
  await refresh()
  return !!error.value || !!data.value?.running
})
onMounted(() => {
  if (data.value?.running) follow()
})

const starting = ref(false)
async function start() {
  if (starting.value) return
  starting.value = true
  try {
    await api.startExport()
    toast.success(t('Export started'))
    track('project.export_requested')
  } catch (e) {
    toast.error(errorCode(e) === 'export_running' ? t('An export is already running') : errorText(t, e))
  }
  await refresh()
  if (data.value?.running) follow()
  starting.value = false
}
</script>

<template>
  <div class="ex">
    <DangerRow :title="t('Export project')" :text="t('All documents, components, lists and media as one archive')">
      <div v-if="data?.available && !running" class="ex__do">
        <GTButton v-if="ready" :as="'a'" :href="api.exportDownloadUrl(ready.id)" download variant="primary" size="sm">
          <GTIcon name="download" size="sm" />
          {{ t('Download') }}
        </GTButton>
        <GTButton variant="outlined" size="sm" :loading="starting" :disabled="theirs" @click="start">
          {{ failed ? t('Try again') : ready ? t('New export') : t('Export') }}
        </GTButton>
      </div>
    </DangerRow>
    <GTAlert v-if="error && !data" variant="error" role="alert">{{ errorText(t, error) }}</GTAlert>
    <p v-else-if="data && !data.available" class="ex__note">
      {{ t('This installation keeps its files where anyone with the address can read them, so a project cannot be exported.') }}
    </p>
    <div v-else-if="running" class="ex__run">
      <GTMeter :value="mine!.percent" :label="t('Export')" />
      <span class="ex__note">{{ t('Exporting, {percent} %. You can leave this page', { percent: mine!.percent }) }}</span>
    </div>
    <template v-else>
      <GTAlert v-if="failed && !theirs" variant="error">{{ t('Export failed') }}. {{ why }}</GTAlert>
      <p v-if="ready" class="ex__note">
        {{ t('Ready: {size}. Only you can download it. It is deleted on {date}', { size: formatBytes(ready.sizeBytes ?? 0, locale), date: date(ready.expiresAt) }) }}
      </p>
    </template>
    <p role="status" class="ex__note">{{ theirs ? t('An export is already running') : '' }}</p>
  </div>
</template>

<style scoped>
.ex {
  display: grid;
  gap: 8px;
}
.ex__do {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.ex__run {
  display: grid;
  gap: 4px;
}
.ex__note {
  margin: 0;
  color: var(--rz-text-muted);
}
.ex__note:empty {
  display: none;
}
</style>
