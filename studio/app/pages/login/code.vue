<script setup lang="ts">
// The second half of a sign-in for a Resotone account with an app (US-R016).
// Every way to sign in that needs a code comes here. The editor's server holds
// the half-finished sign-in, so a reload changes nothing.
import { GTAlert, GTButton } from '@grundtone/vue'

definePageMeta({ bare: true })

const { t } = useT()
const route = useRoute()
const form = useAccountForm()
const code = ref('')
const over = computed(() => form.answer.value?.code === 'sign_in_expired')
const wrong = computed(() => form.answer.value?.code === 'code')
const next = computed(() => nextPath(route.query.next))

const back = () => navigateTo({ path: '/login', query: { next: next.value } })

async function send() {
  const a = await form.submit('second-step', { code: code.value })
  if (a?.user) await navigateTo(next.value)
}
</script>

<template>
  <AuthFrame :heading="t('Enter your code')" :lead="over ? undefined : t('Your account asks for a code from your app when you sign in.')">
    <form class="lc" novalidate @submit.prevent="send">
      <AccountCodeField v-if="!over" v-model="code" :error-text="wrong ? form.error.value : ''" />
      <GTAlert v-if="form.error.value && !wrong" variant="error" class="lc__alert" role="alert">{{ form.error.value }}</GTAlert>
      <GTButton v-if="!over" type="submit" variant="primary" block :loading="form.busy.value">{{ t('Sign in') }}</GTButton>
      <GTButton type="button" variant="outlined" block @click="back">{{ t('Back to sign in') }}</GTButton>
    </form>
  </AuthFrame>
</template>

<style scoped>
.lc {
  display: grid;
  gap: 16px;
}
.lc__alert {
  margin: 0;
}
</style>
