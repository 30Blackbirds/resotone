<script setup lang="ts">
// Deletes a project (US-R045): shows how much it holds, and deletes it once
// its address is typed.
import type { ProjectDetail } from '~/composables/useOrganisations'
import { changeRefusal, restoreNote } from '~/utils/organisations'

const props = defineProps<{ projectId: string }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useT()
const api = useOrganisations()
const ws = useWorkspace()
const installation = useInstallation()
const { item: project, busy, error, stale, load, run } = useConfirmed<ProjectDetail>(open, () => api.project(props.projectId), (e) => changeRefusal(t, e))

const holds = computed(() => {
  const c = project.value?.counts
  if (!c) return []
  return [
    c.documents === 1 ? t('1 document') : t('{n} documents', { n: c.documents }),
    c.assets === 1 ? t('1 file') : t('{n} files', { n: c.assets }),
    c.apiKeys === 1 ? t('1 API key') : t('{n} API keys', { n: c.apiKeys }),
    c.webhooks === 1 ? t('1 webhook') : t('{n} webhooks', { n: c.webhooks }),
    c.members === 1 ? t('1 member') : t('{n} members', { n: c.members }),
  ]
})
const remove = (typed: string) => run((p) => ws.endAccess(() => api.deleteProject(p, typed)))
</script>

<template>
  <DangerConfirmAddress
    action="delete_project"
    v-model:open="open"
    :title="t('Delete {name}?', { name: project?.name ?? t('Project') })"
    :address="project?.slug"
    :confirm-label="t('Delete project')"
    :busy="busy"
    :error="error"
    :stale="stale"
    @reload="load"
    @confirm="remove"
  >
    <template v-if="holds.length">
      <p>{{ t('This is hidden from everyone:') }}</p>
      <ul>
        <li v-for="h in holds" :key="h">{{ h }}</li>
      </ul>
    </template>
    <p>{{ t('Sites that read from it get no content, its API keys stop working, and its webhooks are not sent.') }}</p>
    <p>{{ restoreNote(t, installation.info.value?.binRetentionDays) }}</p>
  </DangerConfirmAddress>
</template>
