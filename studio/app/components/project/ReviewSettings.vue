<script setup lang="ts">
// Whether pages must be approved before they are published (US-R166). An Admin
// turns it on or off, and it counts from that moment.
import { GTAlert, GTToggle } from '@grundtone/vue'
import { errorText } from '~/utils/errorText'
import { atLeast } from '~/utils/workspace'

const { t } = useT()
const ws = useWorkspace()
const api = useResonans()
const canChange = computed(() => !ws.role.value || atLeast(ws.role.value, 'admin'))

const required = ref<boolean | null>(null)
const busy = ref(false)
const error = ref('')
const note = ref('')
onMounted(async () => {
  try {
    required.value = await api.approvalRequired()
  } catch (e) {
    error.value = errorText(t, e)
  }
})

async function set(on: boolean) {
  const before = required.value
  required.value = on
  busy.value = true
  error.value = note.value = ''
  try {
    required.value = await api.setApprovalRequired(on)
    note.value = t('Saved')
    track('project.approval_required_set', { on: on ? 'on' : 'off' })
  } catch (e) {
    required.value = before
    error.value = errorText(t, e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="rs" :aria-label="t('Review')">
    <h2 class="rs__h">{{ t('Review') }}</h2>
    <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
    <GTToggle
      :model-value="required === true"
      name="approval-required"
      :label="t('Pages must be approved before they are published')"
      :help-text="`${t('Off: review is a help, and a Publisher can always publish. On: Publish is switched off until someone other than the last person who changed the page has approved it.')} ${t('Global settings are not pages, and are published without approval.')}`"
      :disabled="!canChange || required === null || busy"
      @update:model-value="set"
    />
    <p v-if="!canChange" class="rz-field__hint">{{ t('Only an Admin can change this.') }}</p>
    <span role="status" class="rz-field__hint">{{ note }}</span>
  </section>
</template>

<style scoped>
.rs { margin-top: 32px; }
.rs__h { margin: 0 0 12px; font-size: 18px; }
</style>
