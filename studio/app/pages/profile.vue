<script setup lang="ts">
// Profile: who the Studio thinks you are. A Resotone account is changed on
// /account; one from a sign-in provider is changed there, not here.
const { t } = useT()
const auth = useAuth()
const user = computed(() => auth.user.value)

const loggingOut = ref(false)
const failed = ref(false)
async function logOut() {
  failed.value = false
  loggingOut.value = true
  try {
    if (await auth.signOut()) return
    await navigateTo('/login')
  } catch {
    failed.value = true
  } finally {
    loggingOut.value = false
  }
}
</script>

<template>
  <div style="max-width: 680px">
    <SettingsTabs />
    <section>
      <div class="rz-sechead">
        <h2>{{ t('Profile') }}</h2>
      </div>
      <template v-if="auth.enabled.value && user">
        <div class="rz-row">
          <span class="rz-row__tile" aria-hidden="true">{{ (userLabel(user) || '?').slice(0, 1) }}</span>
          <div class="rz-row__main">
            <span class="rz-row__name">{{ userLabel(user) }}</span>
            <span v-if="user.email && user.email !== userLabel(user)" class="rz-row__detail">{{ user.email }}</span>
          </div>
          <button type="button" class="rz-btn" :disabled="loggingOut" @click="logOut">{{ t('Log out') }}</button>
        </div>
        <p v-if="failed" class="rz-field__hint" style="color: var(--rz-danger)">{{ t('Logout failed. You are still logged in.') }}</p>
        <p v-if="auth.kind.value === 'account'" class="rz-field__hint" style="margin-top: 16px">
          <NuxtLink to="/account">{{ t('Change your name, address or password') }}</NuxtLink>
        </p>
        <p v-else class="rz-field__hint" style="margin-top: 16px">
          {{ t('Your name and address come from your sign-in provider. Change them there.') }}
        </p>
      </template>
      <p v-else class="rz-field__hint">{{ t('Development mode: nobody is signed in.') }}</p>
    </section>
  </div>
</template>
