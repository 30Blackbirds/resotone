<script setup lang="ts">
// What the inviter can do with an invitation that is not answered: send it
// again, or withdraw one that waits (US-R036). Withdrawing asks first: the
// link stops working and no other is sent. An installation without email sends
// nothing: there it makes a new link to pass on (US-R381).
import { GTButton } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import type { OrgInvitation } from '~/composables/useResonans'

defineProps<{ invitation: OrgInvitation; busy: boolean }>()
defineEmits<{ renew: []; withdraw: [] }>()
const { t } = useT()
const { config } = useAccounts()
const again = computed(() => (config.value?.email === false ? t('Make a new link') : t('Send again')))
const asking = ref(false)
</script>

<template>
  <span class="ia">
    <GTButton variant="outlined" size="sm" :disabled="busy" @click="$emit('renew')">
      {{ invitation.status === 'pending' ? again : t('Renew') }}
    </GTButton>
    <template v-if="invitation.status === 'pending'">
      <GTButton variant="outlined" size="sm" :disabled="busy" @click="asking = true">{{ t('Withdraw') }}</GTButton>
      <ConfirmDialog
        action="withdraw_invitation"
        v-model:open="asking"
        :title="t('Withdraw the invitation?')"
        :message="t('The link {email} got stops working.', { email: invitation.email })"
        :confirm-label="t('Withdraw invitation')"
        :cancel-label="t('Cancel')"
        destructive
        @confirm="$emit('withdraw')"
      />
    </template>
  </span>
</template>

<style scoped>
.ia {
  display: flex;
  gap: 8px;
}
</style>
