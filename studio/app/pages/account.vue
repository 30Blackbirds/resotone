<script setup lang="ts">
// My account: a Resotone account's name, address and password (US-R010,
// US-R011), and the app that gives it sign-in codes (US-R016). A new address or password asks for the current password. A new address takes
// effect when its confirmation link is opened. An account from a sign-in
// provider is changed there, and this page says so.
//
// Not in the design prototype; built from grundtone's form components.
import { GTAlert, GTButton, GTCheckbox, GTCluster, GTInput, GTPasswordInput, GTSummaryItem, GTSummaryList, useToast } from '@grundtone/vue'
import type { Account } from '~/composables/useResonans'

const { t } = useT()
const { myAccount, changeAccount } = useResonans()
const { config, loadConfig } = useAccounts()
const auth = useAuth()
const toast = useToast()
const shell = useShell()

const account = ref<Account | null>(null)
const loadError = ref('')
const name = ref('')
const email = ref('')
const currentPassword = ref('')
const newPassword = ref('')
const signOutOthers = ref(false)
const busy = ref(false)
const error = ref('')
const field = ref('')

function fill(a: Account) {
  account.value = a
  name.value = a.name
  email.value = a.email
}

/** The account again, leaving what is typed in the form. */
async function reload() {
  const a = await myAccount()
  // The address changes elsewhere, when its link is opened. The form follows
  // unless something is typed in it.
  if (account.value && email.value === account.value.email) email.value = a.email
  account.value = a
}
async function appChanged() {
  try {
    await reload()
  } catch {
    loadError.value = t('Your account could not be loaded. Try again in a moment.')
  }
}
// Whether the link to a new address could be delivered shows after a while.
useReread(
  () => (account.value?.pendingEmailFailed ? '' : (account.value?.pendingEmail ?? '')),
  () => reload().catch(() => {}),
)

const loggingOut = ref(false)
async function logOut() {
  loggingOut.value = true
  await shell.logOut()
  loggingOut.value = false
}

onMounted(async () => {
  if (!auth.enabled.value) return // nobody to read
  await loadConfig()
  try {
    fill(await myAccount())
  } catch {
    loadError.value = t('Your account could not be loaded. Try again in a moment.')
  }
})

const own = computed(() => account.value?.provider === 'resotone')
const emailChanged = computed(() => !!account.value && email.value.trim().toLowerCase() !== account.value.email.toLowerCase())
const needsPassword = computed(() => emailChanged.value || !!newPassword.value)
const min = computed(() => config.value?.minPasswordLength ?? 12)

async function save() {
  if (!account.value) return
  busy.value = true
  error.value = ''
  field.value = ''
  const change: Record<string, unknown> = { currentPassword: currentPassword.value, signOutOthers: signOutOthers.value }
  if (name.value.trim() !== account.value.name) change.name = name.value.trim()
  if (emailChanged.value) change.email = email.value.trim()
  if (newPassword.value) change.newPassword = newPassword.value
  try {
    const a = await changeAccount(change as never)
    fill(a)
    if (auth.user.value) auth.user.value = { ...auth.user.value, name: a.name }
    currentPassword.value = ''
    newPassword.value = ''
    signOutOthers.value = false
    toast.success(
      change.email && a.pendingEmail
        ? t('Saved. We sent a link to {email}; the new address counts once you open it.', { email: a.pendingEmail })
        : t('Saved.'),
    )
  } catch (e: unknown) {
    const err = e as { status?: number; statusCode?: number; data?: { code?: string; field?: string } }
    // A wrong current password is shown under that field.
    field.value = err.data?.code === 'current_password' ? 'currentPassword' : (err.data?.field ?? '')
    error.value = refusalText(t, { status: err.statusCode ?? err.status ?? 500, code: err.data?.code, field: err.data?.field }, min.value)
  } finally {
    busy.value = false
  }
}
const fieldError = (f: string) => (field.value === f ? error.value : '')
</script>

<template>
  <div class="acc">
    <GTCluster justify="between" align="center" class="acc__head">
      <h1 class="acc__title">{{ t('My account') }}</h1>
      <GTButton v-if="auth.enabled.value" variant="outlined" :loading="loggingOut" @click="logOut">{{ t('Log out') }}</GTButton>
    </GTCluster>
    <section>
      <p v-if="!auth.enabled.value">{{ t('Development mode: nobody is signed in.') }}</p>
      <GTAlert v-else-if="loadError" variant="error" role="alert">{{ loadError }}</GTAlert>

      <template v-else-if="account">
        <GTSummaryList variant="card" :title="t('Your account')" title-tag="h3">
          <GTSummaryItem :label="t('Name')">{{ account.name }}</GTSummaryItem>
          <GTSummaryItem :label="t('Email')">{{ account.email }}</GTSummaryItem>
          <GTSummaryItem v-if="account.pendingEmail" :label="t('New address, not confirmed yet')">{{ account.pendingEmail }}</GTSummaryItem>
          <GTSummaryItem :label="t('Signs in with')">{{ own ? t('Email and password') : t('Single sign-on') }}</GTSummaryItem>
        </GTSummaryList>

        <GTAlert v-if="account.pendingEmailFailed" variant="error" role="alert" class="acc__gap">
          {{ t('The link to {email} could not be delivered. Check the address and save it again. Your account keeps its address until then.', { email: account.pendingEmail ?? '' }) }}
        </GTAlert>

        <GTAlert v-if="!own" variant="info" class="acc__gap">
          {{ t('Your account is managed by your sign-in provider. Change it there.') }}
        </GTAlert>

        <form v-else class="acc__form" novalidate @submit.prevent="save">
          <h3 class="acc__h">{{ t('Change your details') }}</h3>
          <GTInput v-model="name" :label="t('Name')" name="name" autocomplete="name" block :error-text="fieldError('name')" />
          <GTInput
            v-model="email"
            :label="t('Email')"
            type="email"
            name="email"
            autocomplete="email"
            block
            :help-text="config?.email ? t('A new address gets a link to confirm it.') : t('This installation cannot send email, so the address cannot be changed here.')"
            :disabled="!config?.email"
            :error-text="fieldError('email')"
          />
          <GTPasswordInput
            v-model="newPassword"
            :label="t('New password (optional)')"
            name="new-password"
            autocomplete="new-password"
            :help-text="t('At least {min} characters, and not a common password', { min })"
            :show-label="t('Show')"
            :hide-label="t('Hide')"
            :error-text="fieldError('password')"
          />
          <GTCheckbox v-model="signOutOthers" :label="t('Sign out everywhere else')" name="sign-out-others" />
          <GTPasswordInput
            v-if="needsPassword"
            v-model="currentPassword"
            :label="t('Current password')"
            name="current-password"
            autocomplete="current-password"
            :help-text="t('Needed to change your address or password.')"
            :error-text="fieldError('currentPassword')"
            :show-label="t('Show')"
            :hide-label="t('Hide')"
            required
          />
          <GTAlert v-if="error && !field" variant="error" role="alert">{{ error }}</GTAlert>
          <div>
            <GTButton type="submit" variant="primary" :loading="busy">{{ t('Save changes') }}</GTButton>
          </div>
        </form>

        <AccountSignInCodes v-if="own && account.app" :app="account.app" class="acc__codes" @changed="appChanged" />
      </template>
    </section>
  </div>
</template>

<style scoped>
.acc {
  max-width: 680px;
}
.acc__head {
  margin-bottom: 24px;
}
.acc__title {
  margin: 0;
  font-family: var(--rz-font-display);
  font-size: 28px;
  font-weight: 600;
}
.acc__gap {
  margin-top: 16px;
}
.acc__form {
  display: grid;
  gap: 16px;
  margin-top: 24px;
}
.acc__codes {
  margin-top: 40px;
}
.acc__h {
  margin: 0;
  font-size: 16px;
}
</style>
