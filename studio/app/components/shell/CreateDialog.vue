<script setup lang="ts">
// A new project or organisation, by name (US-R102). The server derives the
// address from the name. A new project is in the open organisation; a new
// organisation opens empty, ready for its first project.
import { GTAlert, GTButton, GTInput, GTModal } from '@grundtone/vue'

const props = defineProps<{ kind: 'project' | 'organisation' }>()
const { t } = useT()
const shell = useShell()
const ws = useWorkspace()

const open = computed(() => shell.dialog.value === `new-${props.kind}`)
const name = ref('')
const busy = ref(false)
const error = ref('')
watch(open, (o) => {
  if (o) {
    name.value = ''
    error.value = ''
  }
})

const title = computed(() => (props.kind === 'project' ? t('New project') : t('New organisation')))
const lead = computed(() =>
  props.kind === 'project'
    ? t('In {org}', { org: ws.org.value?.name || '' })
    : t('An organisation holds projects and the people who work on them'),
)

async function create() {
  const n = name.value.trim()
  if (!n || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const api = useResonans()
    if (props.kind === 'project') {
      const orgId = ws.org.value?.id
      if (!orgId) throw new Error('no organisation')
      const p = await api.createProject(orgId, n)
      await ws.loadMe()
      shell.dialog.value = null
      await ws.openProject({ id: p.id, name: p.name, orgId, role: 'admin' })
    } else {
      const o = await api.createOrganisation(n)
      await ws.loadMe()
      shell.dialog.value = null
      await ws.switchOrg(o.id)
    }
  } catch (e) {
    const status = errorStatus(e)
    error.value =
      status === 403
        ? props.kind === 'organisation'
          ? t('Only the administrator of this installation can create organisations.')
          : t('You may not create this here. Ask an organisation admin.')
        : status === 409
          ? t('That name is taken. Try another.')
          : t('Could not create it. Try again.')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <GTModal :open="open" :title="title" :close-label="t('Close')" @update:open="(v: boolean) => !v && (shell.dialog.value = null)">
    <form :id="`create-${kind}`" class="rz-create" @submit.prevent="create">
      <p class="rz-create__lead">{{ lead }}</p>
      <GTInput v-model="name" :label="t('Name')" required block autocomplete="off" />
      <GTAlert v-if="error" variant="error">{{ error }}</GTAlert>
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="shell.dialog.value = null">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" size="sm" type="submit" :form="`create-${kind}`" :loading="busy" :disabled="!name.trim()">
        {{ kind === 'project' ? t('Create project') : t('Create organisation') }}
      </GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.rz-create {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.rz-create__lead {
  margin: 0;
  color: var(--rz-text-muted);
}
</style>
