<script setup lang="ts">
// Name, email and password, for a new account. With an invitation the address
// is the invited one, and the account joins the invitation's organisation as
// it is created.
import { GTAlert, GTButton, GTInput, GTPasswordInput } from '@grundtone/vue'
import type { AuthUser } from '~/composables/useAuth'

const props = defineProps<{ invitation?: string; email?: string }>()
const emit = defineEmits<{ 'signed-in': [user: AuthUser]; 'check-email': [email: string] }>()

const { t } = useT()
const { config } = useAccounts()
const form = useAccountForm()

const name = ref('')
const email = ref(props.email ?? '')
const password = ref('')
const min = computed(() => config.value?.minPasswordLength ?? 12)

async function create() {
  const body: Record<string, unknown> = { name: name.value.trim(), email: email.value.trim(), password: password.value }
  if (props.invitation) body.invitation = props.invitation
  const a = await form.submit('sign-up', body)
  if (!a?.ok) return
  if (a.user) emit('signed-in', a.user)
  else emit('check-email', email.value.trim())
}
</script>

<template>
  <form class="suf" novalidate @submit.prevent="create">
    <GTInput
      v-model="name"
      :label="t('Name')"
      name="name"
      autocomplete="name"
      required
      block
      :error-text="form.fieldError('name')"
    />
    <GTInput
      v-model="email"
      :label="t('Email')"
      type="email"
      name="email"
      autocomplete="email"
      required
      block
      :disabled="!!invitation && !!props.email"
      :error-text="form.fieldError('email')"
    />
    <GTPasswordInput
      v-model="password"
      :label="t('Password')"
      name="new-password"
      autocomplete="new-password"
      :help-text="t('At least {min} characters, and not a common password', { min })"
      :show-label="t('Show')"
      :hide-label="t('Hide')"
      :error-text="form.fieldError('password')"
      required
    />
    <GTAlert v-if="form.formError.value" variant="error" class="suf__alert" role="alert">{{ form.formError.value }}</GTAlert>
    <GTButton type="submit" variant="primary" block :loading="form.busy.value">{{ t('Create account') }}</GTButton>
  </form>
</template>

<style scoped>
.suf {
  display: grid;
  gap: 16px;
}
.suf__alert {
  margin: 0;
}
</style>
