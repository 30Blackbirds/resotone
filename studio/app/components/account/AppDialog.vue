<script setup lang="ts">
// One change of the app that gives sign-in codes (US-R016): who you are, then
// for a new app its QR code and a code from it, then the recovery codes, which
// are shown this once. What it shows is gone when it closes.
import { GTAlert, GTButton, GTCodeBlock, GTCopyButton, GTIcon, GTModal, GTPasswordInput } from '@grundtone/vue'
import { downloadBlob } from '@grundtone/utils'
import type { AppEnrolment } from '~/composables/useResonans'
import { recoveryFile, type AppChange } from '~/utils/appCodes'

const props = defineProps<{ change: AppChange; hasApp: boolean }>()
const emit = defineEmits<{ close: []; done: [] }>()

const { t } = useT()
const api = useResonans()
const { config } = useAccounts()
const { busy, error, field, wrong, run } = useStepForm()

const step = ref<'prove' | 'scan' | 'keep'>('prove')
const password = ref('')
const code = ref('')
const app = ref<AppEnrolment | null>(null)
const codes = ref<string[]>([])
const body = useTemplateRef<HTMLElement>('body')

const title = computed(
  () => ({ 'set-up': t('Set up an app'), replace: t('Replace app'), codes: t('New recovery codes'), remove: t('Remove app') })[props.change],
)
const lead = computed(
  () =>
    ({
      'set-up': t('First enter your password again.'),
      replace: t('Your current app works until the new one is set up. Then the old app and the old recovery codes stop working.'),
      codes: t('You get ten new recovery codes, and the old ones stop working.'),
      remove: t('Signing in will no longer ask for a code. The app and its recovery codes stop working, and you are signed out everywhere else.'),
    })[props.change],
)

/** The next step, with the keyboard and the screen reader at its start. */
async function go(to: typeof step.value) {
  step.value = to
  code.value = ''
  await nextTick()
  body.value?.querySelector<HTMLElement>('[data-start]')?.focus()
}

async function prove() {
  const me = { currentPassword: password.value, ...(props.hasApp ? { code: code.value } : {}) }
  if (props.change === 'remove') {
    if (!(await run(() => api.removeApp(me)))) return
    track('account.app_removed')
    return emit('done')
  }
  if (props.change === 'codes') {
    if (!(await run(async () => (codes.value = await api.newRecoveryCodes(me))))) return
    track('account.recovery_codes_made')
    return go('keep')
  }
  if (await run(async () => (app.value = await api.startApp(me)))) {
    password.value = ''
    await go('scan')
  }
}

async function confirm() {
  if (!(await run(async () => (codes.value = await api.confirmApp(code.value))))) return
  track('account.app_set_up')
  app.value = null
  await go('keep')
}

const fileTitle = computed(() => t('Recovery codes for {name}', { name: config.value?.installation || 'Resotone' }))
const download = () => downloadBlob(recoveryFile(fileTitle.value, codes.value), 'recovery-codes.txt')
</script>

<template>
  <!-- The recovery codes are not shown again: only the button closes them. -->
  <GTModal open :title="title" :persistent="step === 'keep'" initial-focus="input" @update:open="(v: boolean) => !v && emit('close')">
    <div ref="body">
      <form v-if="step === 'prove'" class="ad" novalidate @submit.prevent="prove">
        <p class="ad__text">{{ lead }}</p>
        <GTPasswordInput
          v-model="password"
          :label="t('Current password')"
          name="current-password"
          autocomplete="current-password"
          :show-label="t('Show')"
          :hide-label="t('Hide')"
          :error-text="wrong('password')"
          required
        />
        <AccountCodeField v-if="hasApp" v-model="code" :error-text="wrong('code')" />
        <GTAlert v-if="error && !field" variant="error" role="alert">{{ error }}</GTAlert>
        <div>
          <GTButton type="submit" :variant="change === 'remove' ? 'negative' : 'primary'" :loading="busy">
            {{ change === 'remove' ? t('Remove app') : change === 'codes' ? t('Make new codes') : t('Continue') }}
          </GTButton>
        </div>
      </form>

      <form v-else-if="step === 'scan' && app" class="ad" novalidate @submit.prevent="confirm">
        <p class="ad__text" data-start tabindex="-1">{{ t('Scan this with your app, or type the key into it. Then enter the code the app shows.') }}</p>
        <img :src="app.qr" :alt="t('QR code with the key below')" class="ad__qr" width="200" height="200" />
        <GTCodeBlock :code="app.secret" :label="t('Key')" :copy-text="t('Copy')" :copied-text="t('Copied')" :copy-label="t('Copy key')" :copied-label="t('Copied')" :failed-text="t('Could not copy')" />
        <AccountCodeField v-model="code" app-only :error-text="wrong('code')" />
        <GTAlert v-if="error && !field" variant="error" role="alert">{{ error }}</GTAlert>
        <div><GTButton type="submit" variant="primary" :loading="busy">{{ t('Turn on') }}</GTButton></div>
      </form>

      <div v-else class="ad">
        <p class="ad__text" data-start tabindex="-1">
          {{ t('Save these recovery codes where you can find them without your phone. Each one signs you in once if you lose your app. They are not shown again.') }}
        </p>
        <ul class="ad__codes" :aria-label="t('Recovery codes')">
          <li v-for="c in codes" :key="c">{{ c }}</li>
        </ul>
        <div class="ad__actions">
          <GTCopyButton :value="codes.join('\n')" :copy-text="t('Copy')" :copied-text="t('Copied')" :failed-text="t('Could not copy')" />
          <GTButton variant="outlined" @click="download"><GTIcon name="download" size="sm" aria-hidden="true" /> {{ t('Download') }}</GTButton>
          <GTButton variant="primary" @click="emit('done')">{{ t('I have saved them') }}</GTButton>
        </div>
      </div>
    </div>
  </GTModal>
</template>

<style scoped>
.ad {
  display: grid;
  gap: 16px;
}
.ad__text {
  margin: 0;
  max-width: 60ch;
}
.ad__text:focus {
  outline: none;
}
/* White in dark mode too: a scanner needs the light margin. */
.ad__qr {
  padding: 8px;
  background: #fff;
  border-radius: var(--rz-radius-sm);
}
.ad__codes {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: 4px 16px;
  margin: 0;
  padding: 16px;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
  font-family: var(--rz-font-mono);
  list-style: none;
}
.ad__codes li {
  margin: 0;
}
.ad__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
