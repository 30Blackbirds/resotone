<script setup lang="ts">
// Withdrawing an invitation asks first: its link stops working.
import { GTButton, GTConfirmDialog } from '@grundtone/vue'
import type { OrgInvitation } from '~/composables/useResonans'

defineProps<{ invitation: OrgInvitation }>()
defineEmits<{ withdraw: [] }>()
const { t } = useT()
const asking = ref(false)
</script>

<template>
  <GTButton variant="outlined" size="sm" @click="asking = true">{{ t('Withdraw') }}</GTButton>
  <GTConfirmDialog
    v-model:open="asking"
    :title="t('Withdraw the invitation?')"
    :message="t('The link {email} got stops working.', { email: invitation.email })"
    :confirm-label="t('Withdraw invitation')"
    :cancel-label="t('Cancel')"
    destructive
    @confirm="$emit('withdraw')"
  />
</template>
