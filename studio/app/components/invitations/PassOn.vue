<script setup lang="ts">
// The link of an invitation that no mail carried, for the inviter to send
// (US-R014).
import type { SentInvitation } from '~/composables/useResonans'

defineProps<{ invitation: SentInvitation }>()
const { t } = useT()
</script>

<template>
  <CopyBox
    :heading="t('No email was sent. Send this link to {email}:', { email: invitation.email })"
    :value="invitation.link ?? ''"
    :hint="t('The link is shown only once. It lets them accept the invitation.')"
  />
</template>
