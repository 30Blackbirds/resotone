<script setup lang="ts">
// Invites a person by email (US-R035). From the organisation: a role there,
// and one in each project they should reach. From a project: a role in it.
// Nobody is offered a role above their own; the server checks it again. An
// installation without email says so first: it makes a link to pass on
// (US-R381).
import { GTAlert, GTButton, GTInput, GTModal, GTRadioGroup, GTSelect } from '@grundtone/vue'
import type { OrgInvitation, SentInvitation } from '~/composables/useResonans'
import { DEFAULT_INVITE_DAYS, INVITE_DAYS, inviteRefusal } from '~/utils/invitations'
import { errorCode } from '~/utils/shell'
import {
  GIVEN_ROLES,
  ORG_ROLES,
  orgRoleLabel,
  projectRoleLabel,
  projectRoleNote,
  type OrgRole,
  type WorkspaceOrg,
  type WorkspaceProject,
} from '~/utils/workspace'

const props = defineProps<{ org: WorkspaceOrg; project?: WorkspaceProject | null; /** Those that wait, to send one again. */ waiting?: OrgInvitation[] }>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ sent: [invitation: SentInvitation]; renew: [invitation: OrgInvitation] }>()
const { t } = useT()
const { config } = useAccounts()
/** Known from the server's settings; while they are not read, nothing is said. */
const noMail = computed(() => config.value?.email === false)

const email = ref('')
const orgRole = ref<OrgRole>('member')
/** The role in each project by id; '' is no access. */
const roles = ref<Record<string, string>>({})
const days = ref('')
const busy = ref(false)
const error = ref('')
/** The open invitation to the address that was refused for having one. */
const again = ref<OrgInvitation>()
watch(
  open,
  (o) => {
    if (!o) return
    email.value = ''
    orgRole.value = 'member'
    roles.value = props.project ? { [props.project.id]: 'editor' } : {}
    days.value = String(DEFAULT_INVITE_DAYS)
    error.value = ''
    again.value = undefined
  },
  { immediate: true },
)

const projects = computed(() => (props.project ? [props.project] : props.org.projects.filter((p) => !p.copying)))
const orgRoles = computed(() =>
  ORG_ROLES.slice(0, ORG_ROLES.indexOf(props.org.role) + 1).map((r) => ({ value: r, label: orgRoleLabel(t, r) })),
)
/** Each role with what it can do. */
const givenRoles = computed(() => GIVEN_ROLES.map((r) => ({ value: r, label: projectRoleLabel(t, r), hint: projectRoleNote(t, r) })))
const projectRoles = computed(() => [{ value: '', label: t('No access') }, ...givenRoles.value.map(({ value, label }) => ({ value, label }))])
const noteOf = (role?: string) => { const r = GIVEN_ROLES.find((x) => x === role); return r && projectRoleNote(t, r) }
const lifetimes = computed(() => INVITE_DAYS.map((d) => ({ value: String(d), label: t('{count} days', { count: d }) })))

async function send() {
  const to = email.value.trim()
  if (!to || busy.value) return
  busy.value = true
  error.value = ''
  again.value = undefined
  try {
    const invitation = await useResonans().createInvitation(props.org.id, {
      email: to,
      orgRole: orgRole.value,
      grants:
        orgRole.value === 'member'
          ? projects.value.flatMap((p) => (roles.value[p.id] ? [{ projectId: p.id, role: roles.value[p.id]! }] : []))
          : [],
      expiresInDays: Number(days.value),
    })
    open.value = false
    emit('sent', invitation)
  } catch (e) {
    error.value = inviteRefusal(t, e, to)
    if (errorCode(e) === 'already_invited') again.value = props.waiting?.find((i) => i.status === 'pending' && i.email.toLowerCase() === to.toLowerCase())
  } finally {
    busy.value = false
  }
}
function sendAgain() {
  open.value = false
  emit('renew', again.value!)
}
</script>

<template>
  <GTModal v-model:open="open" :title="project ? t('Invite to project') : t('Invite member')">
    <form id="invite" class="inv" novalidate @submit.prevent="send">
      <p class="inv__lead">
        {{ project ? t('They join {org} and get access to {project}', { org: org.name, project: project.name }) : t('In {org}', { org: org.name }) }}
      </p>
      <GTAlert v-if="noMail" variant="info">{{ t('This installation cannot send email.') }} {{ t('You get a link to send to them yourself.') }}</GTAlert>
      <GTInput v-model="email" type="email" name="invite-email" :label="t('Email')" required block autocomplete="off" />
      <GTSelect v-if="!project" v-model="orgRole" placeholder="" name="invite-org-role" :label="t('Role in organisation')" :options="orgRoles" />
      <template v-if="orgRole === 'member'">
        <GTRadioGroup v-if="project" v-model="roles[project.id]" name="invite-role" :label="t('Role')" :options="givenRoles" />
        <h3 v-else-if="projects.length" class="inv__h">{{ t('Role in each project') }}</h3>
        <!-- One line for each project, however many there are; what the chosen role can do is under it. -->
        <GTSelect
          v-for="p in project ? [] : projects"
          :key="p.id"
          :model-value="roles[p.id] ?? ''"
          placeholder=""
          :name="`invite-role-${p.id}`"
          :label="p.name"
          :options="projectRoles"
          :help-text="noteOf(roles[p.id])"
          @update:model-value="roles[p.id] = String($event)"
        />
      </template>
      <p v-else class="inv__lead">{{ t('Owners and admins can open every project.') }}</p>
      <GTSelect v-model="days" placeholder="" name="invite-days" :label="t('Valid for')" :options="lifetimes" />
      <GTAlert v-if="error" variant="error" role="alert">
        {{ error }}
        <GTButton v-if="again" type="button" variant="link" size="sm" @click="sendAgain">{{ noMail ? t('Make a new link') : t('Send it again') }}</GTButton>
      </GTAlert>
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="open = false">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" size="sm" type="submit" form="invite" :loading="busy" :disabled="!email.trim()">
        {{ noMail ? t('Create invitation') : t('Send invitation') }}
      </GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.inv {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.inv__lead {
  margin: 0;
  color: var(--rz-text-muted);
}
.inv__h {
  margin: 8px 0 0;
  font-size: 14px;
  font-weight: 500;
  color: var(--rz-text);
}
</style>
