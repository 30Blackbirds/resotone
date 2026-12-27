<script setup lang="ts">
// Create an account. Open only when the installation lets people register
// themselves (it can send mail and allows it). With mail the address is
// confirmed first; the screen then says where the link went.
import { GTAlert, GTButton } from '@grundtone/vue'
import { NuxtLink } from '#components'

definePageMeta({ bare: true })

const { t } = useT()
const { config, loadConfig } = useAccounts()
const again = useSendAgain()
const route = useRoute()
const next = computed(() => nextPath(route.query.next))

onMounted(loadConfig)

const sentTo = ref('')
</script>

<template>
  <AuthCheckEmail
    v-if="sentTo"
    :message="t('We sent a link to confirm your address. Open it to choose your password. It works for 24 hours.')"
    can-resend
    :resending="again.busy.value"
    @back="navigateTo('/login')"
    @resend="again.sendAgain('resend-confirmation', { email: sentTo })"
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
