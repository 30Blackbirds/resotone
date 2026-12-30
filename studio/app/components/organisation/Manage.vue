<script setup lang="ts">
// What can be done to the organisation itself, by role: rename it, leave it,
// delete it. The server checks each again.
import { GTButton, GTIcon, useToast } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import { changeRefusal } from '~/utils/organisations'
import type { WorkspaceOrg } from '~/utils/workspace'

const props = defineProps<{ org: WorkspaceOrg }>()
const { t } = useT()
const ws = useWorkspace()
const toast = useToast()
const owner = computed(() => props.org.role === 'owner')
const dialog = ref<'edit' | 'leave' | 'delete' | null>(null)
const is = (d: 'edit' | 'delete') => computed({ get: () => dialog.value === d, set: (v) => (dialog.value = v ? d : null) })
const editing = is('edit')
const deleting = is('delete')

const leaving = ref(false)
async function leave() {
  const me = ws.me.value?.person.id
  if (!me || leaving.value) return
  leaving.value = true
  try {
    await ws.endAccess(() => useOrganisations().removeMember(props.org.id, me))
  } catch (e) {
    toast.error(changeRefusal(t, e))
  } finally {
    leaving.value = false
    dialog.value = null
  }
}
</script>

<template>
  <section class="om" :aria-label="t('Organisation')">
    <DangerRow v-if="org.role !== 'member'" :title="t('Name and address')" :text="t('What the organisation is called, and its address in Studio')">
      <GTButton variant="outlined" size="sm" @click="dialog = 'edit'">{{ t('Change') }}</GTButton>
    </DangerRow>
    <DangerRow :title="t('Leave {name}', { name: org.name })" :text="t('You lose access to the organisation and every project in it')">
      <GTButton variant="outlined" size="sm" @click="dialog = 'leave'">
        <GTIcon name="log-out" size="sm" />
        {{ t('Leave organisation') }}
      </GTButton>
    </DangerRow>
    <DangerRow v-if="owner" :title="t('Delete {name}', { name: org.name })" :text="t('Only an organisation without projects can be deleted')">
      <GTButton variant="negative" size="sm" @click="dialog = 'delete'">
        <GTIcon name="trash" size="sm" />
        {{ t('Delete organisation') }}
      </GTButton>
    </DangerRow>

    <OrganisationEditDialog v-model:open="editing" :org-id="org.id" :owner="owner" />
    <OrganisationDeleteDialog v-if="owner" v-model:open="deleting" :org-id="org.id" />
    <ConfirmDialog
      action="leave_organisation"
      :open="dialog === 'leave'"
      :title="t('Leave {name}?', { name: org.name })"
      :message="t('You lose access to the organisation and all its projects, and open invitations to you are withdrawn. What you made stays, and API keys and webhooks you set up keep working. Only an admin can let you in again.')"
      :confirm-label="t('Leave')"
      :cancel-label="t('Cancel')"
      :loading="leaving"
      destructive
      @update:open="(v: boolean) => !v && !leaving && (dialog = null)"
      @confirm="leave"
    />
  </section>
</template>

<style scoped>
.om {
  margin-top: 24px;
}
</style>
