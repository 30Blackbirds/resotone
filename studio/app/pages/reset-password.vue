<script setup lang="ts">
// Choose a new password, from the mailed link (/reset-password#<token>). Every
// session of the account ends when it is saved, so the next step is signing in.
import { GTAlert, GTButton, GTPasswordInput, useToast } from '@grundtone/vue'
import { NuxtLink } from '#components'

definePageMeta({ bare: true })

const { t } = useT()
const { config, loadConfig } = useAccounts()
const form = useAccountForm()
const toast = useToast()

const token = ref('')
const password = ref('')
const repeat = ref('')
const mismatch = ref(false)
const min = computed(() => config.value?.minPasswordLength ?? 12)

onMounted(async () => {
  token.value = takeLinkToken()
  await loadConfig()
})

async function save() {
  mismatch.value = password.value !== repeat.value
  if (mismatch.value) return
  const a = await form.submit('reset-password', { token: token.value, password: password.value })
  if (a?.ok) {
    toast.success(t('Password changed. Sign in with the new one.'))
    await navigateTo('/login')
  }
}
</script>

<template>
  <AuthFrame :heading="t('Choose a new password')">
    <GTAlert v-if="!token" variant="error">
      {{ t('This link is not valid. Check that you opened the whole link from the email.') }}
    </GTAlert>
    <form v-else class="rp" novalidate @submit.prevent="save">
      <GTPasswordInput
        v-model="password"
        :label="t('New password')"
        name="new-password"
        autocomplete="new-password"
        :help-text="t('At least {min} characters, and not a common password', { min })"
        :show-label="t('Show')"
        :hide-label="t('Hide')"
        :error-text="form.fieldError('password')"
        required
      />
      <GTPasswordInput
        v-model="repeat"
        :label="t('Repeat it')"
        name="repeat-password"
        autocomplete="new-password"
        :show-label="t('Show')"
        :hide-label="t('Hide')"
        :error-text="mismatch ? t('The two passwords are not the same.') : ''"
        required
      />
      <GTAlert v-if="form.formError.value" variant="error" class="rp__alert" role="alert">{{ form.formError.value }}</GTAlert>
      <GTButton type="submit" variant="primary" block :loading="form.busy.value">{{ t('Save password') }}</GTButton>
    </form>
    <template #foot>
      <GTButton variant="link" :as="NuxtLink" to="/forgot-password">{{ t('Ask for a new link') }}</GTButton>
    </template>
  </AuthFrame>
</template>

<style scoped>
.rp {
  display: grid;
  gap: 16px;
}
.rp__alert {
  margin: 0;
}
</style>
