<script setup lang="ts">
// Leaves the open project (US-R049). Asked from the project menu, since every
// role may leave and only admins reach the project's settings.
import { useToast } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import { changeRefusal } from '~/utils/organisations'

const { t } = useT()
const shell = useShell()
const ws = useWorkspace()
const toast = useToast()
const open = computed(() => shell.dialog.value === 'leave-project' && ws.projectOpen.value)
// The name stays while the answered question goes away.
const name = ref('')
watch(open, (o) => o && (name.value = ws.project.value?.name ?? ''), { immediate: true })
const close = () => (shell.dialog.value = null)

const busy = ref(false)
async function leave() {
  const id = ws.project.value?.id
  if (!id || busy.value) return
  busy.value = true
  try {
    await ws.endAccess(() => useOrganisations().leaveProject(id))
  } catch (e) {
    toast.error(changeRefusal(t, e))
  } finally {
    busy.value = false
    close()
  }
}
</script>

<template>
  <ConfirmDialog
    action="leave_project"
    :open="open"
    :title="t('Leave {name}?', { name })"
    :message="t('You can no longer open the project. What you made stays, and API keys and webhooks you set up keep working. Only an admin can let you in again.')"
    :confirm-label="t('Leave')"
    :cancel-label="t('Cancel')"
    :loading="busy"
    destructive
    @update:open="(v: boolean) => !v && !busy && close()"
    @confirm="leave"
  />
</template>
