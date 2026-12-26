<script setup lang="ts">
// A mailed sign-in link lands here (/login/link#<token>): one use, 15 minutes.
definePageMeta({ bare: true })
const { t } = useT()
</script>

<template>
  <AuthLinkLanding action="redeem-link" again="email-link" :heading="t('Sign in')" @done="navigateTo('/')" />
</template>
