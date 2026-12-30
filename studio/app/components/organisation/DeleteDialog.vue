<script setup lang="ts">
// Deletes an organisation without projects (US-R026), after its address is
// typed. The server refuses one that has projects, live or in the bin.
import type { OrganisationDetail } from '~/composables/useOrganisations'
import { changeRefusal, restoreNote } from '~/utils/organisations'
import { errorCode, errorStatus } from '~/utils/shell'

const props = defineProps<{ orgId: string }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useT()
const api = useOrganisations()
const ws = useWorkspace()
const installation = useInstallation()
const { item: org, busy, error, stale, load, run } = useConfirmed<OrganisationDetail>(open, () => api.organisation(props.orgId), refusal)

function refusal(e: unknown) {
  return errorStatus(e) === 409 && !errorCode(e)
    ? t('It still has projects, or projects that were deleted and can be restored. Move or delete them first; deleted ones must be removed for good.')
    : changeRefusal(t, e)
}
const remove = (typed: string) => run((o) => ws.endAccess(() => api.deleteOrganisation(o, typed)))
</script>

<template>
  <DangerConfirmAddress
    action="delete_organisation"
    v-model:open="open"
    :title="t('Delete {name}?', { name: org?.name ?? t('Organisation') })"
    :address="org?.slug"
    :confirm-label="t('Delete organisation')"
    :busy="busy"
    :error="error"
    :stale="stale"
    @reload="load"
    @confirm="remove"
  >
    <p>{{ t('It disappears for everyone in it, and its open invitations stop working. Its address stays reserved.') }}</p>
    <p>{{ restoreNote(t, installation.info.value?.binRetentionDays) }}</p>
  </DangerConfirmAddress>
</template>
