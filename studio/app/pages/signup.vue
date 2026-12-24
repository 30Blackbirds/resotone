<script setup lang="ts">
// Create an account. Open only when the installation lets people register
// themselves (it can send mail and allows it). With mail the address is
// confirmed first; the screen then says where the link went.
import { GTAlert, GTButton, useToast } from '@grundtone/vue'
import { NuxtLink } from '#components'

definePageMeta({ bare: true })

const { t } = useT()
const { config, loadConfig } = useAccounts()
const resend = useAccountForm()
const toast = useToast()
const route = useRoute()
const next = computed(() => nextPath(route.query.next))

onMounted(loadConfig)

const sentTo = ref('')
async function sendAgain() {
  const a = await resend.submit('resend-confirmation', { email: sentTo.value })
  if (a?.ok) toast.success(t('Sent again. Check your email.'))
  else if (resend.error.value) toast.error(resend.error.value)
}
</script>

<template>
  <AuthCheckEmail
    v-if="sentTo"
    :message="t('We sent a link to confirm your address. Open it to choose your password. It works for 24 hours.')"
    can-resend
    :resending="resend.busy.value"
    @back="navigateTo('/login')"
    @resend="sendAgain"
  />
  <AuthFrame v-else :heading="t('Create an account')" :lead="config?.organisationCreation ? t('You can create an organisation once you are in') : undefined">
    <GTAlert v-if="config && !config.selfRegistration" variant="info">
      {{ t('This installation does not let people create accounts. Ask an administrator to invite you.') }}
    </GTAlert>
    <AuthSignUpForm v-else @signed-in="navigateTo(next)" @check-email="sentTo = $event" />
    <template #foot>
      {{ t('Already have an account?') }} <GTButton variant="link" :as="NuxtLink" to="/login">{{ t('Sign in') }}</GTButton>
    </template>
  </AuthFrame>
</template>
