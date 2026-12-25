<script setup lang="ts">
// Moves the project to another organisation the person owns (US-R047). It asks
// the server what the move would do, and says who gains and who loses access,
// before it can be confirmed.
import { GTAlert, GTButton, GTCheckbox, GTInput, GTModal, GTSelect, useToast } from '@grundtone/vue'
import type { ProjectDetail, ProjectMove } from '~/composables/useOrganisations'
import { addressRefusal, changeRefusal } from '~/utils/organisations'
import { errorCode } from '~/utils/shell'
import type { WorkspaceOrg, WorkspaceProject } from '~/utils/workspace'

const props = defineProps<{ project: WorkspaceProject; from: WorkspaceOrg; targets: WorkspaceOrg[] }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useT()
const api = useOrganisations()
const ws = useWorkspace()
const toast = useToast()

const to = ref('')
const plan = ref<ProjectMove | null>(null)
const addMissing = ref(false)
const address = ref('')
const addressError = ref('')
const { item, busy, error, stale, load, run } = useConfirmed<ProjectDetail>(open, () => api.project(props.project.id), (e) => {
  addressError.value = addressRefusal(t, e)
  return addressError.value ? '' : changeRefusal(t, e)
})
const target = computed(() => props.targets.find((o) => o.id === to.value))
watch(open, () => (to.value = ''))
watch(to, () => {
  plan.value = null
  addMissing.value = false
  address.value = ''
  addressError.value = ''
  if (!stale.value) error.value = ''
  void preview()
})
/** Asks what the move would do now. The choices already made stay. */
async function preview() {
  const orgId = to.value
  if (!orgId) return
  try {
    const p = await api.previewMove(props.project.id, orgId)
    if (to.value === orgId) plan.value = p
  } catch (e) {
    if (to.value === orgId) error.value = changeRefusal(t, e)
  }
}
const reload = () => Promise.all([load(), preview()])

const names = (ids: string[]) =>
  ids
    .map((id) => {
      const p = plan.value?.people.find((x) => x.personId === id)
      const name = p?.displayName || t('Somebody without a name')
      return p?.disabled ? t('{name} (disabled)', { name }) : name
    })
    .join(', ')
const ready = computed(
  () => !!item.value && !!plan.value && !busy.value && !stale.value && (!plan.value.missing.length || addMissing.value) && (!plan.value.slugTaken || !!address.value.trim()),
)
const move = () =>
  ready.value &&
  run(async (p) => {
    addressError.value = ''
    try {
      await api.moveProject(p, {
        orgId: to.value,
        ...(addMissing.value && { addMissingMembers: true }),
        ...(plan.value?.slugTaken && { slug: address.value.trim() }),
      })
    } catch (e) {
      // Not as the preview said any more: show what must be answered now.
      if (['address_taken', 'members_missing'].includes(errorCode(e) ?? '')) await preview()
      throw e
    }
    toast.success(t('{project} is now in {org}', { project: p.name, org: target.value?.name ?? '' }))
    await ws.moved(to.value)
  })
</script>

<template>
  <GTModal v-model:open="open" :title="t('Move {name}', { name: project.name })" :close-label="t('Close')">
    <form id="move-project" class="mv" @submit.prevent="move">
      <GTSelect
        v-model="to"
        name="move-to"
        :label="t('Move to')"
        :placeholder="t('Choose an organisation')"
        :options="targets.map((o) => ({ value: o.id, label: o.name }))"
      />
      <template v-if="plan && target">
        <GTAlert variant="warning">
          {{ t('Owners and admins of {to} get access to the settings, webhooks and API keys of the project. Those of {from} lose it.', { to: target.name, from: from.name }) }}
        </GTAlert>
        <dl class="mv__who">
          <dt>{{ t('Get access') }}</dt>
          <dd>{{ names(plan.gains) || t('Nobody new') }}</dd>
          <dt>{{ t('Lose access') }}</dt>
          <dd>{{ names(plan.loses) || t('Nobody') }}</dd>
        </dl>
        <GTCheckbox
          v-if="plan.missing.length"
          v-model="addMissing"
          :label="t('Add the project\'s members who are not in {org}', { org: target.name })"
          :help-text="t('They become members there and keep their role in the project: {names}. The project cannot move without them.', { names: names(plan.missing) })"
        />
        <GTInput
          v-if="plan.slugTaken"
          v-model="address"
          :label="t('New address')"
          :help-text="t('{address} is taken in {org}. Use lowercase letters, digits and dashes.', { address: plan.slug, org: target.name })"
          :error-text="addressError"
          required
          block
          autocomplete="off"
        />
        <p class="mv__same">{{ t('Content, files, API keys, webhooks and the project id stay the same.') }}</p>
      </template>
      <DangerRefusal :error="error || (plan?.slugTaken ? '' : addressError)" :stale="stale" @reload="reload" />
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="open = false">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" size="sm" type="submit" form="move-project" :loading="busy" :disabled="!ready">{{ t('Move project') }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.mv {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.mv__who {
  display: grid;
  grid-template-columns: max-content 1fr;
  gap: 8px 16px;
  margin: 0;
}
.mv__who dt {
  color: var(--rz-text-muted);
}
.mv__who dd {
  margin: 0;
}
.mv__same {
  margin: 0;
  color: var(--rz-text-muted);
}
</style>
