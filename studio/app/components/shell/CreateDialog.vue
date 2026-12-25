<script setup lang="ts">
// A new project or organisation (US-R102). A project has only a name; the
// server derives its address. An organisation also has its address in Studio
// and, if wanted, the first members to invite (US-R021). What was not carried
// by mail, or could not be sent, is shown before the dialog closes.
import { GTAlert, GTButton, GTInput, GTModal } from '@grundtone/vue'
import type { SentInvitation } from '~/composables/useResonans'
import { DEFAULT_INVITE_DAYS } from '~/utils/invitations'
import { addressFrom, addressRefusal, emailList } from '~/utils/organisations'

const props = defineProps<{ kind: 'project' | 'organisation' }>()
const { t } = useT()
const shell = useShell()
const ws = useWorkspace()

const open = computed(() => shell.dialog.value === `new-${props.kind}`)
const name = ref('')
/** The address as typed; until then it follows the name. */
const typedAddress = ref<string | null>(null)
const address = computed({ get: () => typedAddress.value ?? addressFrom(name.value), set: (v) => (typedAddress.value = v) })
const invite = ref('')
const busy = ref(false)
const error = ref('')
const addressError = ref('')
const inviteError = ref('')
/** The new organisation's invitations that still need the person. */
const left = ref<{ links: SentInvitation[]; failed: string[] } | null>(null)
watch(open, (o) => {
  if (!o) return
  name.value = invite.value = error.value = addressError.value = inviteError.value = ''
  typedAddress.value = null
  left.value = null
})
watch(address, () => (addressError.value = ''))
/** Not while it saves: the links it may have to show would be lost. */
function close() {
  if (!busy.value) shell.dialog.value = null
}

const title = computed(() =>
  left.value ? t('Organisation created') : props.kind === 'project' ? t('New project') : t('New organisation'),
)
const lead = computed(() =>
  props.kind === 'project'
    ? t('In {org}', { org: ws.org.value?.name || '' })
    : t('An organisation holds projects and the people who work on them'),
)

async function createProject(n: string) {
  const orgId = ws.org.value?.id
  if (!orgId) throw new Error('no organisation')
  const p = await useResonans().createProject(orgId, n)
  await ws.loadMe()
  shell.dialog.value = null
  await ws.openProject({ id: p.id, name: p.name, orgId, role: 'admin' })
}

async function createOrganisation(n: string) {
  const { emails, wrong } = emailList(invite.value)
  inviteError.value = wrong.length ? t('Not an email address: {addresses}', { addresses: wrong.join(', ') }) : ''
  if (wrong.length) return
  const api = useResonans()
  const o = await api.createOrganisation(n, address.value.trim() || undefined)
  const links: SentInvitation[] = []
  const failed: string[] = []
  for (const email of emails) {
    try {
      const i = await api.createInvitation(o.id, { email, orgRole: 'member', grants: [], expiresInDays: DEFAULT_INVITE_DAYS })
      if (i.link) links.push(i)
    } catch {
      failed.push(email)
    }
  }
  await ws.loadMe()
  if (links.length || failed.length) left.value = { links, failed }
  else shell.dialog.value = null
  await ws.switchOrg(o.id)
}

async function create() {
  const n = name.value.trim()
  if (!n || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await (props.kind === 'project' ? createProject(n) : createOrganisation(n))
  } catch (e) {
    addressError.value = props.kind === 'organisation' ? addressRefusal(t, e) : ''
    error.value = addressError.value ? '' : refusal(errorStatus(e))
  } finally {
    busy.value = false
  }
}

function refusal(status: number | undefined): string {
  if (status === 403) {
    return props.kind === 'organisation'
      ? t('Only the administrator of this installation can create organisations.')
      : t('You may not create this here. Ask an organisation admin.')
  }
  if (status !== 409) return t('Could not create it. Try again.')
  return props.kind === 'organisation'
    ? t('You are already in as many organisations as one person can be.')
    : t('That name is taken. Try another.')
}
</script>

<template>
  <GTModal :open="open" :title="title" :close-label="t('Close')" @update:open="(v: boolean) => !v && close()">
    <div v-if="left" class="rz-create">
      <InvitationsPassOn v-for="i in left.links" :key="i.id" :invitation="i" />
      <GTAlert v-if="left.failed.length" variant="warning">
        {{ t('Not invited: {addresses}. Invite them again from Members.', { addresses: left.failed.join(', ') }) }}
      </GTAlert>
    </div>
    <form v-else :id="`create-${kind}`" class="rz-create" novalidate @submit.prevent="create">
      <p class="rz-create__lead">{{ lead }}</p>
      <GTInput v-model="name" :label="t('Name')" :maxlength="100" required block autocomplete="off" />
      <template v-if="kind === 'organisation'">
        <GTInput
          v-model="address"
          :label="t('Address in Studio')"
          :help-text="t('Lowercase letters, digits and dashes')"
          :error-text="addressError"
          block
          autocomplete="off"
        />
        <GTInput
          v-model="invite"
          :label="t('Invite members')"
          :placeholder="t('Emails, separated by commas')"
          :help-text="t('You can do this later')"
          :error-text="inviteError"
          block
          autocomplete="off"
        />
      </template>
      <GTAlert v-if="error" variant="error" role="alert">
        {{ error }}
        <OrganisationContacts v-if="kind === 'project' && ws.org.value" :org-id="ws.org.value.id" />
      </GTAlert>
    </form>
    <template #footer>
      <GTButton v-if="left" variant="primary" size="sm" :disabled="busy" @click="close">{{ t('Done') }}</GTButton>
      <template v-else>
        <GTButton variant="secondary" size="sm" :disabled="busy" @click="close">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" size="sm" type="submit" :form="`create-${kind}`" :loading="busy" :disabled="!name.trim()">
          {{ kind === 'project' ? t('Create project') : t('Create organisation') }}
        </GTButton>
      </template>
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
