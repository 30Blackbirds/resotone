<script setup lang="ts">
// "Codes from an app" on My account (US-R016): whether one is set up, and the
// ways to change it. Coming here from a role that needs one opens the set-up at
// once, and goes back when it is done.
import { GTAlert, GTButton, GTSummaryItem, GTSummaryList } from '@grundtone/vue'
import type { AppState } from '~/composables/useResonans'
import type { AppChange } from '~/utils/appCodes'

const props = defineProps<{ app: AppState }>()
const emit = defineEmits<{ changed: [] }>()

const { t, date, dateTime } = useT()
const route = useRoute()
const change = ref<AppChange | null>(null)

onMounted(() => {
  if (route.query.setup && props.app.available && !props.app.setUp && !props.app.waitUntil) change.value = 'set-up'
})

async function done() {
  const { setup, next } = route.query
  change.value = null
  // The role this was needed for can be used now.
  await useWorkspace().loadMe()
  if (setup) await navigateTo(nextPath(next))
  else emit('changed')
}
</script>

<template>
  <section class="sic" aria-labelledby="sign-in-codes">
    <h3 id="sign-in-codes" class="sic__h">{{ t('Codes from an app') }}</h3>
    <p class="sic__text">{{ t('With an app such as a password manager or an authenticator, signing in also asks for a code that only you have.') }}</p>

    <template v-if="app.setUp">
      <GTSummaryList variant="card" :title="t('Your app')" title-tag="h4">
        <GTSummaryItem :label="t('Set up')">{{ date(app.since) }}</GTSummaryItem>
        <GTSummaryItem :label="t('Recovery codes left')">{{ app.recoveryCodesLeft }}</GTSummaryItem>
      </GTSummaryList>
      <GTAlert v-if="app.recoveryCodesLeft < 3" variant="warning">{{ t('You have few recovery codes left. Make new ones, so you can sign in if you lose your app.') }}</GTAlert>
      <div class="sic__actions">
        <GTButton v-if="app.available" variant="outlined" @click="change = 'replace'">{{ t('Replace app') }}</GTButton>
        <GTButton variant="outlined" @click="change = 'codes'">{{ t('New recovery codes') }}</GTButton>
        <GTButton variant="outlined" @click="change = 'remove'">{{ t('Remove app') }}</GTButton>
      </div>
    </template>
    <GTAlert v-else-if="!app.available" variant="info">{{ t('This installation has not turned on codes from an app.') }}</GTAlert>
    <GTAlert v-else-if="app.waitUntil" variant="info">
      {{ t('Your password was reset by email or your address changed. To keep your account safe, an app can be set up from {time}.', { time: dateTime(app.waitUntil) }) }}
    </GTAlert>
    <div v-else>
      <GTButton variant="primary" @click="change = 'set-up'">{{ t('Set up an app') }}</GTButton>
    </div>

    <AccountAppDialog v-if="change" :change="change" :has-app="app.setUp" @close="change = null" @done="done" />
  </section>
</template>

<style scoped>
.sic {
  display: grid;
  gap: 16px;
}
.sic__h,
.sic__text {
  margin: 0;
}
.sic__h {
  font-size: 16px;
}
.sic__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
