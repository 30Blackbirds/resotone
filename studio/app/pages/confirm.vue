<script setup lang="ts">
// A new account's confirmation link lands here (/confirm#<token>). The person
// chooses the account's password here: whoever signed up with the address may
// not be its owner, so only the password chosen with the mailed link counts.
// Confirming signs the person in. An address change has its own page
// (/confirm-email).
import { GTAlert, GTButton, GTPasswordInput, useToast } from '@grundtone/vue'

definePageMeta({ bare: true })

const { t } = useT()
const { config, loadConfig } = useAccounts()
const form = useAccountForm()
const toast = useToast()

const token = ref('')
const password = ref('')
const min = computed(() => config.value?.minPasswordLength ?? 12)

onMounted(async () => {
  token.value = takeLinkToken()
  await loadConfig()
})

async function confirm() {
  const a = await form.submit('confirm', { token: token.value, password: password.value })
  if (a?.ok) {
    toast.success(t('Your address is confirmed.'))
    await navigateTo(a.user ? '/' : '/login')
  }
}
</script>

<template>
  <AuthFrame :heading="t('Confirm your address')" :lead="token ? t('Choose the password you will sign in with.') : undefined">
    <GTAlert v-if="!token" variant="error">
      {{ t('This link is not valid. Check that you opened the whole link from the email.') }}
    </GTAlert>
    <form v-else class="cf" novalidate @submit.prevent="confirm">
      <GTPasswordInput
        v-model="password"
        :label="t('Password')"
        name="new-password"
        autocomplete="new-password"
        :help-text="t('At least {min} characters', { min })"
        :show-label="t('Show')"
        :hide-label="t('Hide')"
        :error-text="form.fieldError('password')"
      />
      <GTAlert v-if="form.formError.value" variant="error" class="cf__alert" role="alert">{{ form.formError.value }}</GTAlert>
      <GTButton type="submit" variant="primary" block :loading="form.busy.value">{{ t('Confirm and sign in') }}</GTButton>
    </form>
  </AuthFrame>
</template>

<style scoped>
.cf {
  display: grid;
  gap: 16px;
}
.cf__alert {
  margin: 0;
}
</style>
