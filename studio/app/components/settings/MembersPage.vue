<script setup lang="ts">
// Members and roles (US-R315-R317): who can open the project, with a role that
// is changed here and applied with Save, or through the organisation. Its other
// members are listed without access, to give one a role. An invitation goes
// through the organisation, which sends the mail (US-R035).
import { GTButton, GTIcon, GTSelect, GTTable, useToast } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import SaidText from '~/components/SaidText.vue'
import SettingsPage from '~/components/settings/SettingsPage.vue'
import type { ProjectMember } from '~/composables/useOrganisations'
import type { OrgInvitation } from '~/composables/useResonans'
import { notDelivered } from '~/utils/invitations'
import { changeRefusal } from '~/utils/organisations'
import { GIVEN_ROLES, PROJECT_ROLES, projectRoleLabel, projectRoleNote, type ProjectRole } from '~/utils/workspace'

const { t, date } = useT()
const toast = useToast()
const auth = useAuth()
const ws = useWorkspace()
const api = useOrganisations()
/** The project, when it can have members: dev mode has no sign-in. */
const project = computed(() => (auth.enabled.value ? ws.project.value : null))
const org = computed(() => ws.org.value?.name ?? '')

const members = ref<ProjectMember[]>([])
const problem = ref('')
async function load() {
  if (!project.value) return
  try {
    members.value = await api.projectMembers(project.value.id, { everyone: true })
    problem.value = ''
  } catch {
    problem.value = t('Could not load the members. Try again.')
  }
}

// --- roles ----------------------------------------------------------------------
/** The roles chosen and not saved, by person. */
const chosen = ref<Record<string, string>>({})
const roleOf = (m: ProjectMember) => chosen.value[m.personId] ?? m.role
const changes = computed(() => members.value.filter((m) => roleOf(m) !== m.role))
const nameOf = (m: ProjectMember) => m.displayName || m.email || t('No name')
const rows = computed(() => members.value.map((m) => ({ id: m.personId, member: m })))
const member = (row: Record<string, unknown>) => row.member as ProjectMember
const columns = computed(() => [
  { key: 'name', label: t('Name') },
  { key: 'role', label: t('Role'), width: '34%' },
  { key: 'actions', label: t('Actions'), labelHidden: true, width: '200px' },
])
/** Why the role is not changed here, for who has it from the organisation. */
const fromOrg = (m: ProjectMember) =>
  m.orgRole === 'owner' ? t('Admin, owner of {org}', { org: org.value }) : m.orgRole === 'admin' ? t('Admin, through the organisation') : ''
/** The roles to give; the one a person has is there too, also when it is one
 *  Studio does not offer. */
const rolesFor = (m: ProjectMember) =>
  [...new Set([...(m.role === 'none' ? ['none'] : []), ...GIVEN_ROLES, ...(m.role === 'none' ? [] : [m.role])])].map((r) => ({
    value: r,
    label: r === 'none' ? t('No access') : projectRoleLabel(t, r),
  }))

/** The roles to explain: those to give, and any other that somebody has. */
const explained = computed(() =>
  PROJECT_ROLES.filter((r) => (GIVEN_ROLES as readonly ProjectRole[]).includes(r) || members.value.some((m) => m.role === r)),
)

async function save() {
  const id = project.value!.id
  try {
    for (const m of changes.value) {
      await api.setProjectRole(id, m.personId, roleOf(m))
      m.role = roleOf(m)
    }
  } catch (e) {
    return changeRefusal(t, e)
  }
  const own = ws.me.value?.person.id
  if (own && own in chosen.value) await ws.loadMe() // what they may do here follows
  chosen.value = {}
  await load()
  return true
}

// --- removing -------------------------------------------------------------------
const removing = reactive({ open: false, id: '', name: '', busy: false })
const mayRemove = (m: ProjectMember) => m.orgRole === 'member' && m.role !== 'none' && m.personId !== ws.me.value?.person.id
async function remove() {
  removing.busy = true
  try {
    await api.removeProjectMember(project.value!.id, removing.id)
    delete chosen.value[removing.id]
    toast.success(t('Member removed'))
  } catch (e) {
    toast.error(changeRefusal(t, e))
  }
  await load()
  Object.assign(removing, { open: false, busy: false })
}

// --- invitations ----------------------------------------------------------------
const invitations = useInvitations(() => project.value?.orgId, () => project.value?.id)
const inviting = ref(false)
onMounted(() => {
  void load()
  void invitations.load()
})
function detail(i: OrgInvitation) {
  const role = projectRoleLabel(t, i.grants.find((g) => g.projectId === project.value?.id)?.role ?? '')
  if (i.status === 'declined') return `${role} · ${t('Invitation declined')}`
  const on = date(i.expiresAt)
  return `${role} · ${i.status === 'expired' ? t('expired {date}', { date: on }) : t('expires {date}', { date: on })}`
}
</script>

<template>
  <SettingsPage v-slot="{ canChange }" page="members" :title="t('Members and roles')" :dirty="changes.length > 0" :problem="problem" :save="project ? save : undefined">
    <p v-if="!project" class="mp__text">{{ t('Development mode has no sign-in, so there are no members. Every space is open to you.') }}</p>
    <template v-else>
      <InvitationsPassOn v-if="invitations.passOn.value" :invitation="invitations.passOn.value" />
      <div class="rz-tablebox rz-tablebox--short">
        <GTTable :columns="columns" :rows="rows" :caption="t('Members and roles')" variant="borderless" density="compact" responsive>
          <template #cell-name="{ row }">
            <div class="mp__who">
              <span class="rz-row__tile" aria-hidden="true">{{ (member(row).displayName || member(row).email || '?').slice(0, 1) }}</span>
              <div class="mp__name">
                {{ nameOf(member(row)) }}
                <span v-if="member(row).email || member(row).status === 'disabled'" class="mp__detail">{{ [member(row).email, member(row).status === 'disabled' && t('Disabled')].filter(Boolean).join(' · ') }}</span>
              </div>
            </div>
          </template>
          <template #cell-role="{ row }">
            <span v-if="fromOrg(member(row)) || !canChange">{{ fromOrg(member(row)) || projectRoleLabel(t, member(row).role) }}</span>
            <GTSelect
              v-else
              :model-value="roleOf(member(row))"
              placeholder=""
              size="sm"
              :name="`role-${member(row).personId}`"
              :aria-label="t('Role for {name}', { name: nameOf(member(row)) })"
              :options="rolesFor(member(row))"
              @update:model-value="chosen[member(row).personId] = String($event)"
            />
          </template>
          <template #cell-actions="{ row }">
            <GTButton v-if="canChange && mayRemove(member(row))" variant="outlined" size="sm" :aria-label="t('Remove from project: {name}', { name: nameOf(member(row)) })" @click="Object.assign(removing, { open: true, id: member(row).personId, name: nameOf(member(row)) })">{{ t('Remove from project') }}</GTButton>
          </template>
        </GTTable>
        <button v-if="canChange" type="button" class="rz-addrow" @click="inviting = true"><GTIcon name="plus" size="sm" aria-hidden="true" />{{ t('Invite to project') }}</button>
      </div>

      <section v-if="invitations.failed.value || invitations.open.value.length" :aria-label="t('Invitations')">
        <h3 class="mp__h">{{ t('Invitations') }}</h3>
        <p v-if="invitations.failed.value" class="mp__text mp__text--error" role="alert">{{ t('Could not load the invitations. Try again.') }}</p>
        <div v-for="i in invitations.open.value" :key="i.id" class="rz-row">
          <span class="rz-row__tile" aria-hidden="true">{{ i.email.slice(0, 1) }}</span>
          <div class="rz-row__main">
            <span class="rz-row__name">{{ i.email }}</span>
            <span class="rz-row__detail">{{ detail(i) }}</span>
            <span v-if="notDelivered(i)" class="rz-row__detail mp__text--error">{{ t('The email could not be delivered. Check the address.') }}</span>
          </div>
          <InvitationsActions :invitation="i" :busy="invitations.renewing.value" @renew="invitations.renew(i)" @withdraw="invitations.withdraw(i)" />
        </div>
      </section>

      <div class="rz-field__hint">
        <h3 class="mp__h">{{ t('What each role can do') }}</h3>
        <dl class="mp__roles">
          <template v-for="r in explained" :key="r">
            <dt>{{ projectRoleLabel(t, r) }}</dt>
            <dd>{{ projectRoleNote(t, r) }}</dd>
          </template>
        </dl>
      </div>

      <p v-if="canChange" class="mp__text">
        <SaidText :text="t('{activity} shows who changed members and roles')">
          <template #activity><NuxtLink :to="{ query: { overlay: 'activity', tab: 'people' } }">{{ t('Activity') }}</NuxtLink></template>
        </SaidText>
      </p>

      <InvitationsInviteDialog v-if="ws.org.value" v-model:open="inviting" :org="ws.org.value" :project="project" :waiting="invitations.open.value" @sent="invitations.sent" @renew="invitations.renew" />
      <ConfirmDialog
        v-model:open="removing.open"
        action="remove_member"
        :title="t('Remove {name} from the project?', { name: removing.name })"
        :message="t('They can no longer open the project. Their drafts and comments stay in it, and they keep their other projects.')"
        :confirm-label="t('Remove from project')"
        :cancel-label="t('Cancel')"
        :loading="removing.busy"
        destructive
        @confirm="remove"
      />
    </template>
  </SettingsPage>
</template>

<style scoped>
.mp__text {
  margin: 0;
}
.mp__text a {
  color: inherit;
  text-decoration: underline;
}
.mp__text--error {
  color: var(--rz-danger);
}
.mp__who {
  display: flex;
  align-items: center;
  gap: 12px;
}
.mp__name {
  min-width: 0;
  overflow-wrap: anywhere;
}
.mp__detail {
  display: block;
  color: var(--rz-text-muted);
  font-size: 13px;
}
.mp__h {
  margin: 0 0 8px;
  color: var(--rz-text);
  font-size: 16px;
  font-weight: 600;
}
.mp__roles {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: 4px 16px;
  margin: 0;
}
.mp__roles dd {
  margin: 0;
}
</style>
