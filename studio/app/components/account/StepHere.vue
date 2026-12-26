<script setup lang="ts">
// What a Resotone account does about a role that asks for the second step
// (US-R016): gives the code here, or goes to set an app up.
import { GTAlert, GTButton, GTSpinner } from '@grundtone/vue'
import type { AppState } from '~/composables/useResonans'

const { t, dateTime } = useT()
const { start, used } = useSecondStep()
const { myAccount, confirmStep } = useResonans()

const app = ref<AppState | null>(null)
const failed = ref(false)
const code = ref('')
const { busy, error, wrong, run } = useStepForm()

onMounted(async () => {
  try {
    app.value = (await myAccount()).app ?? null
    failed.value = !app.value
  } catch {
    failed.value = true
  }
})

async function confirm() {
  if (await run(() => confirmStep(code.value))) await used()
}
</script>

<template>
  <GTAlert v-if="failed" variant="error" role="alert">{{ t('Your account could not be loaded. Try again in a moment.') }}</GTAlert>
  <GTSpinner v-else-if="!app" size="sm" :aria-label="t('Loading…')" />
  <form v-else-if="app.setUp" class="sh" novalidate @submit.prevent="confirm">
    <AccountCodeField v-model="code" :error-text="wrong('code')" />
    <GTAlert v-if="error && !wrong('code')" variant="error" role="alert">{{ error }}</GTAlert>
    <div><GTButton type="submit" variant="primary" :loading="busy">{{ t('Continue') }}</GTButton></div>
  </form>
  <GTAlert v-else-if="!app.available" variant="warning">
    {{ t('This installation has not turned on codes from an app. Ask its administrator, or ask an owner for a role that does not need them.') }}
  </GTAlert>
  <GTAlert v-else-if="app.waitUntil" variant="warning">
    {{ t('Your password was reset by email or your address changed. To keep your account safe, an app can be set up from {time}.', { time: dateTime(app.waitUntil) }) }}
  </GTAlert>
  <div v-else class="sh">
    <p class="sh__text">{{ t('Set up an app that gives you codes. It takes a minute, and you come back here.') }}</p>
    <div><GTButton variant="primary" @click="start()">{{ t('Set up an app') }}</GTButton></div>
  </div>
</template>

<style scoped>
.sh {
  display: grid;
  gap: 16px;
  max-width: 400px;
}
.sh__text {
  margin: 0;
}
</style>
