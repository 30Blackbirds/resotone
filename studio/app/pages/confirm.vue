<script setup lang="ts">
// A confirmation link lands here (/confirm#<token>): a new account's address,
// which also signs the person in, or a changed address on an existing account.
import { useToast } from '@grundtone/vue'
import type { AccountAnswer } from '~/composables/useAccounts'

definePageMeta({ bare: true })
const { t } = useT()
const toast = useToast()

async function done(a: AccountAnswer) {
  if (a.data.purpose === 'email_change') {
    toast.success(t('Your new address is confirmed.'))
    // The guard sends someone who is not signed in to /login, and back here.
    await navigateTo('/account')
    return
  }
  toast.success(t('Your address is confirmed.'))
  await navigateTo(a.user ? '/' : '/login')
}
</script>

<template>
  <AuthLinkLanding action="confirm" :heading="t('Confirm your address')" @done="done" />
</template>
