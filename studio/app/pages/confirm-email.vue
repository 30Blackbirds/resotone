<script setup lang="ts">
// An address change's link lands here (/confirm-email#<token>): the account
// moves to the new address, and the person goes back to their account.
import { useToast } from '@grundtone/vue'

definePageMeta({ bare: true })
const { t } = useT()
const toast = useToast()

async function done() {
  toast.success(t('Your new address is confirmed.'))
  // The guard sends someone who is not signed in to /login, and back here.
  await navigateTo('/account')
}
</script>

<template>
  <AuthLinkLanding action="confirm-email" :heading="t('Confirm your new address')" @done="done" />
</template>
