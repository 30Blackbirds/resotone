<script setup lang="ts">
// "Check your email": what was sent and how long it works, a way back, and,
// when the screen can, a way to send it again. It never says whether the mail
// arrived: nobody is signed in, and that would show who has an account.
import { GTButton } from '@grundtone/vue'

defineProps<{ message: string; canResend?: boolean; resending?: boolean }>()
defineEmits<{ back: []; resend: [] }>()
const { t } = useT()
</script>

<template>
  <AuthFrame :heading="t('Check your email')" :lead="message">
    <GTButton variant="outlined" block @click="$emit('back')">{{ t('Back to sign in') }}</GTButton>
    <template v-if="canResend" #foot>
      {{ t('No email?') }}
      <GTButton variant="link" :disabled="resending" @click="$emit('resend')">{{ t('Send again') }}</GTButton>
    </template>
  </AuthFrame>
</template>
