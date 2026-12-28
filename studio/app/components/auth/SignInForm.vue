<script setup lang="ts">
// Email and password, as on the sign-in screen and on an invitation. A
// refusal shows above the button. A failed sign-in never says why, so where
// mail works it also offers the confirmation link again: an address that is
// not confirmed yet is one of the reasons. Where the sign-in needs a code too,
// the page that asks for it goes on to `next`.
import { GTAlert, GTButton, GTInput, GTPasswordInput, useToast } from '@grundtone/vue'
import { NuxtLink } from '#components'
import type { AuthUser } from '~/composables/useAuth'

const props = defineProps<{ email?: string; lockEmail?: boolean; submitLabel?: string; next?: string }>()
const emit = defineEmits<{ 'signed-in': [user: AuthUser]; 'update:email': [email: string] }>()

const { t } = useT()
const { config } = useAccounts()
const form = useAccountForm()
const resend = useAccountForm()
const toast = useToast()

const email = ref(props.email ?? '')
const password = ref('')
watch(() => props.email, (v) => { if (v) email.value = v })
watch(email, (v) => emit('update:email', v))

async function signIn() {
  const a = await form.submit('sign-in', { email: email.value.trim(), password: password.value }, props.next)
  if (a?.ok && a.user) emit('signed-in', a.user)
}

async function sendAgain() {
  const a = await resend.submit('resend-confirmation', { email: email.value.trim() })
  if (a?.ok) toast.success(t('If your address is waiting to be confirmed, a new link is on its way.'))
}
</script>

<template>
  <form class="sif" novalidate @submit.prevent="signIn">
    <GTInput
      v-model="email"
      :label="t('Email')"
      type="email"
      name="email"
      autocomplete="username"
      required
      block
      :disabled="lockEmail"
      :error-text="form.fieldError('email')"
    />
    <div class="sif__pw">
      <GTPasswordInput
        v-model="password"
        :label="t('Password')"
        name="password"
        autocomplete="current-password"
        :show-label="t('Show')"
        :hide-label="t('Hide')"
        :error-text="form.fieldError('password')"
        required
      />
      <GTButton v-if="config?.email" variant="link" :as="NuxtLink" class="sif__forgot" to="/forgot-password">{{ t('Forgot password') }}</GTButton>
    </div>
    <GTAlert v-if="form.formError.value" variant="error" class="sif__alert" role="alert">
      {{ form.formError.value }}
      <p v-if="form.answer.value?.code === 'credentials' && config?.email" class="sif__help">
        {{ t('Have you not confirmed your address yet?') }}
        <GTButton variant="link" :disabled="resend.busy.value" @click="sendAgain">{{ t('Send the link again') }}</GTButton>
      </p>
      <!-- Without mail there is no reset link to offer (US-R381). -->
      <p v-if="form.answer.value?.code === 'credentials' && config && !config.email" class="sif__help">
        {{ t('Forgot your password? Ask the administrator of this installation for help.') }}
        <template v-if="config.supportAddress">{{ t('Write to {address}.', { address: config.supportAddress }) }}</template>
      </p>
    </GTAlert>
    <GTAlert v-if="resend.error.value" variant="error" class="sif__alert" role="alert">{{ resend.error.value }}</GTAlert>
    <GTButton type="submit" variant="primary" block :loading="form.busy.value">{{ submitLabel || t('Sign in') }}</GTButton>
  </form>
</template>

<style scoped>
.sif {
  display: grid;
  gap: 16px;
}
.sif__pw {
  display: grid;
  gap: 4px;
}
.sif__forgot {
  justify-self: end;
  font-size: 13px;
}
.sif__alert {
  margin: 0;
}
.sif__help {
  margin: 4px 0 0;
}
</style>
