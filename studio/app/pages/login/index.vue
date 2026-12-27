<script setup lang="ts">
// Sign in. What the screen offers comes from the installation: a Resotone
// account (email and password), a mailed sign-in link when it can send mail,
// single sign-on when the editor's server is configured for it, and "Create
// an account" when people may register themselves. In dev mode the guard never
// sends anyone here, and the page says so.
import { GTAlert, GTButton, GTDivider } from '@grundtone/vue'
import { NuxtLink } from '#components'
import type { AuthUser } from '~/composables/useAuth'

definePageMeta({ bare: true })

const { t } = useT()
const { enabled, ready, refresh, signIn } = useAuth()
const { config, loadConfig } = useAccounts()
const link = useAccountForm()
const again = useSendAgain()
const route = useRoute()

// The route guard and the server's callback each say WHY someone is here, and
// each reason is its own message: an editor who cannot tell "the service is
// down" from "your login expired" will just click again and again.
const reason = computed(() => route.query.reason as string | undefined)
const next = computed(() => nextPath(route.query.next))
const loaded = ref(false)

onMounted(async () => {
  if (!ready.value) {
    try {
      await refresh()
    } catch {
      // Shown below as "could not reach"; nothing else to do here.
    }
  }
  if (enabled.value) await loadConfig()
  loaded.value = true
})

// The sign-in link goes to the address typed in the form above it.
const linkTo = ref('')
const linkSent = ref(false)
const emailField = ref('')
async function emailLink() {
  const email = emailField.value.trim()
  if (!email) {
    link.error.value = t('Enter your email address first.')
    return
  }
  const a = await link.submit('email-link', { email })
  if (a?.ok) {
    linkTo.value = email
    linkSent.value = true
  }
}

function signedIn(_user: AuthUser) {
  navigateTo(next.value)
}

const accounts = computed(() => !!config.value?.accounts)
// Single sign-on when it is configured, and as before accounts existed when
// the installation could not say what it offers.
const showSso = computed(() => !!config.value?.sso || (loaded.value && !accounts.value))
const signupTo = computed(() => (next.value === '/' ? '/signup' : `/signup?next=${encodeURIComponent(next.value)}`))
</script>

<template>
  <AuthCheckEmail
    v-if="linkSent"
    :message="t('We sent a sign-in link to {email}. It works for 15 minutes. If the address is not confirmed yet, the link confirms it and you choose your password.', { email: linkTo })"
    can-resend
    :resending="again.busy.value"
    @back="linkSent = false"
    @resend="again.sendAgain('email-link', { email: linkTo })"
  />
  <AuthFrame v-else :heading="t('Sign in')" :lead="t('to Resotone')">
    <GTAlert v-if="ready && !enabled" variant="info">
      {{ t('No login service is configured for this environment, so login is turned off. Resotone is running in development mode.') }}
    </GTAlert>

    <template v-else>
      <GTAlert v-if="reason === 'unreachable'" variant="warning" class="lg__reason">
        {{ t('We could not reach the login service. You have not been logged out; we just do not know whether you are logged in.') }}
      </GTAlert>
      <GTAlert v-else-if="reason === 'expired'" variant="warning" class="lg__reason">
        {{ t('The login attempt expired, or was started in another tab. Try again.') }}
      </GTAlert>
      <GTAlert v-else-if="reason === 'refused'" variant="warning" class="lg__reason">
        {{ t('The login service said no, or its answer could not be verified. Try again, and let us know if it keeps happening.') }}
      </GTAlert>

      <GTAlert v-else-if="reason === 'provider'" variant="warning" class="lg__reason" role="alert">
        {{ t('Single sign-on does not work right now, because its login service did not answer. Try again in a moment.') }}
        <template v-if="accounts">{{ t('Signing in with a password still works.') }}</template>
      </GTAlert>

      <template v-if="accounts">
        <AuthSignInForm :next="next" @signed-in="signedIn" @update:email="emailField = $event" />
        <template v-if="config?.email">
          <GTDivider spacing="md" :label="t('or')" />
          <GTButton variant="outlined" block :loading="link.busy.value" @click="emailLink">
            {{ t('Email me a sign-in link') }}
          </GTButton>
          <GTAlert v-if="link.error.value" variant="error" class="lg__reason" role="alert">{{ link.error.value }}</GTAlert>
        </template>
      </template>

      <template v-if="showSso">
        <GTDivider v-if="accounts && !config?.email" spacing="md" :label="t('or')" />
        <div v-else-if="accounts" class="lg__gap" />
        <GTButton :variant="accounts ? 'outlined' : 'primary'" block @click="signIn(next)">
          {{ config?.ssoName ? t('Continue with {name}', { name: config.ssoName }) : t('Continue with single sign-on') }}
        </GTButton>
      </template>
    </template>

    <template v-if="config?.selfRegistration" #foot>
      {{ t('New here?') }} <GTButton variant="link" :as="NuxtLink" :to="signupTo">{{ t('Create an account') }}</GTButton>
    </template>
  </AuthFrame>
</template>

<style scoped>
.lg__reason {
  margin: 0 0 16px;
}
.lg__gap {
  height: 8px;
}
</style>
