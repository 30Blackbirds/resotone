<script setup lang="ts">
// Where a mailed link lands: it takes the token from the #fragment, runs one
// account action with it, and either moves on or says why it could not. The
// sign-in link and the confirmation link differ only in what they do next.
import { GTAlert, GTButton, GTSpinner } from '@grundtone/vue'
import type { AccountAction, AccountAnswer } from '~/composables/useAccounts'

const props = defineProps<{ action: AccountAction; heading: string }>()
const emit = defineEmits<{ done: [answer: AccountAnswer] }>()

const { t } = useT()
const form = useAccountForm()
const missing = ref(false)

onMounted(async () => {
  const token = takeLinkToken()
  if (!token) {
    missing.value = true
    return
  }
  const a = await form.submit(props.action, { token })
  if (a?.ok) emit('done', a)
})
</script>

<template>
  <AuthFrame :heading="heading">
    <GTAlert v-if="missing" variant="error" role="alert">
      {{ t('This link is not valid. Check that you opened the whole link from the email.') }}
    </GTAlert>
    <GTAlert v-else-if="form.error.value" variant="error" role="alert">{{ form.error.value }}</GTAlert>
    <p v-else class="ll__wait"><GTSpinner size="sm" :aria-label="t('Loading…')" /> {{ t('One moment…') }}</p>
    <GTButton v-if="missing || form.error.value" variant="outlined" block class="ll__back" @click="navigateTo('/login')">
      {{ t('Back to sign in') }}
    </GTButton>
  </AuthFrame>
</template>

<style scoped>
.ll__wait {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--rz-text-muted);
}
.ll__back {
  margin-top: 16px;
}
</style>
