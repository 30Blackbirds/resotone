<script setup lang="ts">
// The link of an invitation that no mail carried, for the inviter to send
// (US-R014).
import { GTCopyBox } from '@grundtone/vue'
import type { SentInvitation } from '~/composables/useResonans'
import { copyTexts } from '~/utils/grundtoneTexts'

defineProps<{ invitation: SentInvitation }>()
const { t } = useT()
</script>

<template>
  <div role="status">
    <GTCopyBox
      :heading="t('No email was sent. Send this link to {email}:', { email: invitation.email })"
      :value="invitation.link ?? ''"
      :hint="t('The link is shown only once. It lets them accept the invitation.')"
      v-bind="copyTexts(t)"
    />
  </div>
</template>
