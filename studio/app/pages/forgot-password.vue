<script setup lang="ts">
// Forgot password: a link to choose a new one goes to the address, if an
// account uses it. The answer is the same either way, so this screen cannot be
// used to find out who has an account. An installation that cannot send mail
// says so instead of offering a form whose link would never arrive.
import { GTAlert, GTButton, GTInput } from '@grundtone/vue'
import { NuxtLink } from '#components'

definePageMeta({ bare: true })

const { t } = useT()
const { config, loadConfig } = useAccounts()
const form = useAccountForm()
const again = useSendAgain()
const email = ref('')
const sentTo = ref('')
/** The installation cannot send mail, so there is no link to offer. */
const noMail = computed(() => !!config.value && !config.value.email)

onMounted(loadConfig)

async function send() {
  const a = await form.submit('forgot-password', { email: email.value.trim() })
  if (a?.ok) sentTo.value = email.value.trim()
}
</script>

<template>
  <AuthCheckEmail
    v-if="sentTo"
    :message="t('If an account uses {email}, we sent it a link to choose a new password. It works for 1 hour.', { email: sentTo })"
    can-resend
    :resending="again.busy.value"
    @back="navigateTo('/login')"
    @resend="again.sendAgain('forgot-password', { email: sentTo })"
  />
  <AuthFrame v-else :heading="t('Forgot password')" :lead="noMail ? undefined : t('We email you a link to choose a new one')">
    <GTAlert v-if="noMail" variant="info">
      {{ t('Resetting a password needs email, and the administrator has not set up email for this installation. Ask the administrator of this installation to help you sign in.') }}
      <template v-if="config?.supportAddress">{{ t('Write to {address}.', { address: config.supportAddress }) }}</template>
    </GTAlert>
    <form v-else class="fp" novalidate @submit.prevent="send">
      <GTInput
        v-model="email"
        :label="t('Email')"
        type="email"
        name="email"
        autocomplete="email"
        required
        block
        :error-text="form.fieldError('email')"
      />
      <GTAlert v-if="form.formError.value" variant="error" class="fp__alert" role="alert">{{ form.formError.value }}</GTAlert>
      <GTButton type="submit" variant="primary" block :loading="form.busy.value">{{ t('Send link') }}</GTButton>
    </form>
    <template #foot>
      <GTButton variant="link" :as="NuxtLink" to="/login">{{ t('Back to sign in') }}</GTButton>
    </template>
  </AuthFrame>
</template>

<style scoped>
.fp {
  display: grid;
  gap: 16px;
}
.fp__alert {
  margin: 0;
}
</style>
