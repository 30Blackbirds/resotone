<script setup lang="ts">
// Renames an organisation (its admins) and changes its address (its owners)
// (US-R025).
import { GTButton, GTInput, GTModal } from '@grundtone/vue'
import type { OrganisationDetail } from '~/composables/useOrganisations'
import { addressRefusal, changeRefusal } from '~/utils/organisations'

const props = defineProps<{ orgId: string; owner: boolean }>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useT()
const api = useOrganisations()
const ws = useWorkspace()

const name = ref('')
const address = ref('')
const addressError = ref('')
const { item: org, busy, error, stale, load, run } = useConfirmed<OrganisationDetail>(open, () => api.organisation(props.orgId), (e) => {
  addressError.value = addressRefusal(t, e)
  return addressError.value ? '' : changeRefusal(t, e)
})
watch(org, (o) => {
  addressError.value = ''
  name.value = o?.name ?? ''
  address.value = o?.slug ?? ''
})

const save = () =>
  run(async (o) => {
    addressError.value = ''
    const [n, a] = [name.value.trim(), address.value.trim()]
    const change = { ...(n !== o.name && { name: n }), ...(props.owner && a !== o.slug && { slug: a }) }
    if (!Object.keys(change).length) return
    await api.updateOrganisation(o, change)
    await ws.loadMe()
  })
</script>

<template>
  <GTModal v-model:open="open" :title="t('Name and address')" :close-label="t('Close')">
    <form id="edit-organisation" class="oe" @submit.prevent="save">
      <template v-if="org">
        <GTInput v-model="name" :label="t('Name')" :maxlength="100" required block autocomplete="off" />
        <GTInput
          v-model="address"
          :label="t('Address in Studio')"
          :help-text="owner ? t('Lowercase letters, digits and dashes') : t('Only an owner may change the address.')"
          :error-text="addressError"
          :readonly="!owner"
          required
          block
          autocomplete="off"
        />
      </template>
      <DangerRefusal :error="error" :stale="stale" @reload="load" />
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="open = false">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" size="sm" type="submit" form="edit-organisation" :loading="busy" :disabled="!name.trim() || !address.trim() || stale">
        {{ t('Save') }}
      </GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.oe {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
</style>
