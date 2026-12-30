<script setup lang="ts">
// Duplicate (US-R319): opens the dialog, and says how far the person's last
// copy of this project is, or why it failed.
import { GTAlert, GTButton, GTIcon, GTMeter } from '@grundtone/vue'
import { errorText } from '~/utils/errorText'
import { missingFilesNote } from '~/utils/projects'
import type { WorkspaceProject } from '~/utils/workspace'

const props = defineProps<{ project: WorkspaceProject }>()
const { t } = useT()
const ws = useWorkspace()
const api = useOrganisations()

const { data, error, refresh } = await useAsyncData('duplicates', () => api.duplicates(props.project.id))
const mine = computed(() => data.value?.duplicate)
const running = computed(() => mine.value?.state === 'queued' || mine.value?.state === 'running')
/** Another Admin's: this person is told of it, and no more. */
const theirs = computed(() => !!data.value?.running && !running.value)
const failed = computed(() => (mine.value?.state === 'failed' ? mine.value : null))
const ready = computed(() => (mine.value?.state === 'done' ? mine.value : null))
/** The copy, while the person can open it. */
const copy = computed(() => ws.org.value?.projects.find((p) => p.id === mine.value?.projectId))
const why = computed(() =>
  failed.value?.errorCode === 'storage_full'
    ? t('There is no room left where files are kept. Tell the administrator of this installation.')
    : failed.value?.errorCode === 'timeout'
      ? t('It took too long. Try without the content, or ask the administrator of this installation.')
      : t('Nothing of the copy is left, and nothing in this project is changed.'),
)

const follow = useFollow(async () => {
  await refresh()
  if (error.value || data.value?.running) return true
  await ws.loadMe()
  return false
})
onMounted(() => {
  if (data.value?.running) follow()
})
const asking = ref(false)
</script>

<template>
  <div class="dup">
    <DangerRow :title="t('Duplicate project')" :text="t('Copies components and lists, optionally the content')">
      <GTButton v-if="data" variant="outlined" size="sm" :disabled="data.running" @click="asking = true">
        <GTIcon name="copy" size="sm" />
        {{ failed ? t('Try again') : t('Duplicate') }}
      </GTButton>
    </DangerRow>
    <GTAlert v-if="error && !data" variant="error" role="alert">{{ errorText(t, error) }}</GTAlert>
    <div v-else-if="running" class="dup__run">
      <GTMeter :value="mine!.percent" :label="t('Copying')" />
      <span class="dup__note">{{ t('Copying to {name}, {percent} %. You can leave this page', { name: mine!.name, percent: mine!.percent }) }}</span>
    </div>
    <GTAlert v-else-if="failed && !theirs" variant="error">{{ t('{name} could not be made', { name: failed.name }) }}. {{ why }}</GTAlert>
    <template v-else-if="ready && copy">
      <p class="dup__note">
        {{ t('{name} is ready', { name: copy.name }) }}.
        <GTButton variant="link" size="sm" @click="ws.openProject(copy)">{{ t('Open it') }}</GTButton>
      </p>
      <GTAlert v-if="ready.missingFiles" variant="warning">{{ missingFilesNote(t, ready.missingFiles) }}</GTAlert>
    </template>
    <p role="status" class="dup__note">{{ theirs ? t('A copy of this project is already being made.') : '' }}</p>
    <ProjectDuplicateDialog v-if="data" v-model:open="asking" :project="project" :content-available="data.contentAvailable" :again="failed" />
  </div>
</template>

<style scoped>
.dup {
  display: grid;
  gap: 8px;
}
.dup__run {
  display: grid;
  gap: 4px;
}
.dup__note {
  margin: 0;
  color: var(--rz-text-muted);
}
.dup__note:empty {
  display: none;
}
</style>
