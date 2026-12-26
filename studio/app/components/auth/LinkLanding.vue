<script setup lang="ts">
// Where a mailed link lands: it takes the token from the #fragment, runs one
// account action with it, and either moves on or says why it could not. The
// sign-in link and the confirmation link differ only in what they do next.
// A sign-in link past its time can be sent again from here (US-R005): the old
// link says which address it was for.
import { GTAlert, GTButton, GTSpinner, useToast } from '@grundtone/vue'
import type { AccountAction, AccountAnswer } from '~/composables/useAccounts'

const props = defineProps<{
  action: AccountAction
  heading: string
  /** The action that mails the link again, for a link that can be. */
  again?: AccountAction
}>()
const emit = defineEmits<{ done: [answer: AccountAnswer] }>()

const { t } = useT()
const form = useAccountForm()
const resend = useAccountForm()
const toast = useToast()
const missing = ref(false)
let token = ''
const canSendAgain = computed(() => !!props.again && form.answer.value?.code === 'link_expired')

onMounted(async () => {
  token = takeLinkToken()
  if (!token) {
    missing.value = true
    return
  }
  const a = await form.submit(props.action, { token })
  if (a?.ok && !a.secondStep) emit('done', a)
})

async function sendAgain() {
  const a = await resend.submit(props.again!, { token })
  if (a?.ok) toast.success(t('Sent again. Check your email.'))
  else if (resend.error.value) toast.error(resend.error.value)
}
</script>

<template>
  <AuthFrame :heading="heading">
    <GTAlert v-if="missing" variant="error" role="alert">
      {{ t('This link is not valid. Check that you opened the whole link from the email.') }}
    </GTAlert>
    <GTAlert v-else-if="form.error.value" variant="error" role="alert">{{ form.error.value }}</GTAlert>
    <p v-else class="ll__wait"><GTSpinner size="sm" :aria-label="t('Loading…')" /> {{ t('One moment…') }}</p>
    <GTButton v-if="canSendAgain" variant="primary" block class="ll__back" :loading="resend.busy.value" @click="sendAgain">{{ t('Send again') }}</GTButton>
    <GTButton v-if="missing || form.error.value" variant="outlined" block class="ll__back" @click="navigateTo('/login')">
      {{ t('Back to sign in') }}
    </GTButton>
  </AuthFrame>
</template>

<style scoped>
.ll__wait {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--rz-text-muted);
}
.ll__back {
  margin-top: 16px;
}
</style>
