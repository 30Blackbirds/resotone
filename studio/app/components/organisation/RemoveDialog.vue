<script setup lang="ts">
// The question before a member is removed (US-R031): what they lose, and what
// stays and keeps working.
import ConfirmDialog from '~/components/ConfirmDialog.vue'

defineProps<{ name: string; org: string; busy: boolean }>()
const open = defineModel<boolean>('open', { required: true })
defineEmits<{ confirm: [] }>()
const { t } = useT()
</script>

<template>
  <ConfirmDialog
    action="remove_member"
    v-model:open="open"
    :title="t('Remove {name} from {org}?', { name, org })"
    :confirm-label="t('Remove member')"
    :cancel-label="t('Cancel')"
    :loading="busy"
    destructive
    @confirm="$emit('confirm')"
  >
    <ul class="rm">
      <li>{{ t('{name} loses access to the organisation and all its projects', { name }) }}</li>
      <li>{{ t('Open invitations to them are withdrawn') }}</li>
      <li>{{ t('What they made stays') }}</li>
      <li>{{ t('API keys they created keep working, and so do their webhooks. Revoke them in each project if they should stop') }}</li>
    </ul>
  </ConfirmDialog>
</template>

<style scoped>
.rm {
  margin: 0;
  padding-left: 20px;
}
</style>
