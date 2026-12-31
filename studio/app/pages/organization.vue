<script setup lang="ts">
// The organisation's members (US-R027): who is in it, with their role there
// and in its projects, and who is invited (US-R036). An organisation admin sees
// everyone, invites more (US-R035), and disables and removes people (US-R031,
// US-R032); a member sees how many there are and whom to ask (US-R028). A normal
// page, not an overlay. What happened in the organisation is in a tab beside
// them, for those who run it (US-R348). In dev mode there is no sign-in, so
// there are no members to show.
import { GTAlert, GTAvatar, GTButton, GTCard, GTIcon, GTTable, GTTabPanel, GTTabs, useToast } from '@grundtone/vue'
import ActivityFilters from '~/components/activity/ActivityFilters.vue'
import type { OrgInvitation, OrgMember, OrgMemberList } from '~/composables/useResonans'
import type { ActivityFilter } from '~/utils/activity/entries'
import { grantList, notDelivered } from '~/utils/invitations'
import { changeRefusal } from '~/utils/organisations'
import { disabledNote, orgRoleLabel } from '~/utils/workspace'

const { t } = useT()
const auth = useAuth()
const ws = useWorkspace()
const api = useOrganisations()
const toast = useToast()

/** Whether the person runs the organisation: sees its members and invites. */
const admin = computed(() => auth.enabled.value && !!ws.org.value && !ws.org.value.disabled && ws.org.value.role !== 'member')
const invitations = useInvitations(() => (admin.value ? ws.org.value?.id : undefined))
const inviting = ref(false)

// --- The tabs, which are in the address (?tab=) ---

const route = useRoute()
const router = useRouter()
const happened = computed(() => admin.value && route.query.tab === 'activity')
const tabs = computed(() => ({
  modelValue: happened.value ? 'activity' : 'members',
  tabs: [
    { id: 'members', label: t('Members') },
    { id: 'activity', label: t('What happened') },
  ],
  variant: 'segment' as const,
  fit: true,
  ariaLabel: ws.org.value?.name,
  class: 'rz-feedtabs mem__tabs mem__gap',
  'onUpdate:modelValue': (id: string) => router.push({ query: { ...route.query, tab: id === 'members' ? undefined : id } }),
}))
const people = computed(() => (list.value?.members ?? []).map((m) => ({ id: m.personId, name: nameOf(m) })))

/** What the rows of "What happened" are narrowed by. */
const kinds = computed(() => [
  { value: 'projects', label: t('Projects') },
  { value: 'people', label: t('People and invitations') },
  { value: 'organisation', label: t('Organisation') },
])
const everything = (): ActivityFilter => ({ member: '', kind: '' })
const filter = ref(everything())

const list = ref<OrgMemberList | null>(null)
const failed = ref(false)
/** Reads the members of the open organisation; an answer about one that was
 *  left meanwhile is dropped. */
async function load() {
  const id = ws.org.value?.id
  failed.value = false
  if (!auth.enabled.value || !id || ws.org.value?.disabled) return
  try {
    const answer = await api.members(id)
    if (ws.org.value?.id === id) list.value = answer
  } catch {
    if (ws.org.value?.id === id) failed.value = true
  }
}
watch(
  () => ws.org.value?.id,
  () => {
    list.value = null
    filter.value = everything()
    invitations.passOn.value = null
    void invitations.load()
    void load()
  },
  { immediate: true },
)

// --- Disabling and removing (US-R031, US-R032) ---

/** The member asked about, and whether the question is on screen. */
const removing = ref<OrgMember | null>(null)
const asking = ref(false)
/** The person a change is on its way for. */
const changing = ref('')

/** Oneself leaves below the table; an owner is changed by owners only. */
const mayChange = (m: OrgMember) =>
  admin.value && m.personId !== ws.me.value?.person.id && (m.role !== 'owner' || ws.org.value?.role === 'owner')

/** Makes the change, says how it went, and reads the list again either way. */
async function change(m: OrgMember, act: (orgId: string) => Promise<unknown>, done: string) {
  const id = ws.org.value?.id
  if (!id || changing.value) return
  changing.value = m.personId
  try {
    await act(id)
    toast.success(done)
  } catch (e) {
    toast.error(changeRefusal(t, e))
  } finally {
    changing.value = ''
  }
  await Promise.all([load(), invitations.load()])
}
const nameOf = (m: OrgMember) => m.displayName || m.email || ''
const setDisabled = (m: OrgMember, disabled: boolean) =>
  change(m, (org) => api.setMemberDisabled(org, m.personId, disabled), disabled ? t('{name} is disabled', { name: nameOf(m) }) : t('{name} is enabled', { name: nameOf(m) }))
async function remove() {
  const m = removing.value
  if (!m) return
  await change(m, (org) => api.removeMember(org, m.personId), t('{name} is removed. API keys they created keep working.', { name: nameOf(m) }))
  asking.value = false
}

const columns = computed(() => [
  { key: 'name', label: t('Name') },
  { key: 'email', label: t('Email') },
  { key: 'role', label: t('Role in organisation') },
  { key: 'projects', label: t('Projects') },
  ...(rows.value.some((r) => r.invitation || r.member) ? [{ key: 'action', label: t('Actions'), labelHidden: true, width: '200px' }] : []),
])
/** What someone reaches: an owner or admin every project. */
const reach = (role: string, grants: Parameters<typeof grantList>[1]) =>
  role === 'member' ? grantList(t, grants) || t('None') : t('All')
const waiting = (i: OrgInvitation) =>
  i.status === 'expired' ? t('Invitation expired') : i.status === 'declined' ? t('Invitation declined') : t('Invited')

interface Row extends Record<string, unknown> {
  name: string
  disabled?: boolean
  /** Set when the person may change the member. */
  member?: OrgMember
  invitation?: OrgInvitation
}
const rows = computed<Row[]>(() => [
  ...(list.value?.members ?? []).map((m) => ({
    name: nameOf(m),
    disabled: m.status === 'disabled',
    member: mayChange(m) ? m : undefined,
    email: m.email ?? '',
    role: orgRoleLabel(t, m.role),
    projects: reach(m.role, m.projects),
  })),
  ...invitations.open.value.map((i) => ({
    name: waiting(i),
    email: i.email,
    role: orgRoleLabel(t, i.orgRole),
    projects: reach(i.orgRole, i.grants),
    invitation: i,
  })),
])
const invited = (row: Record<string, unknown>) => (row as Row).invitation
const memberOf = (row: Record<string, unknown>) => ((row as Row).member ? [(row as Row).member!] : [])
function ask(m: OrgMember) {
  removing.value = m
  asking.value = true
}
</script>

<template>
  <div class="rz-desk__page">
    <GTCard variant="window" :title="happened ? ws.org.value!.name : t('{org} members', { org: ws.org.value?.name || '' })" class="rz-win">
      <div class="mem__head">
        <div>
          <h1 class="mem__h">{{ happened ? t('What happened') : t('Members') }}</h1>
          <p class="mem__sub">{{ happened ? t('Projects and people in {org}', { org: ws.org.value?.name || '' }) : t('Everyone in {org}, and what they may do', { org: ws.org.value?.name || '' }) }}</p>
        </div>
        <GTButton v-if="admin && !happened" variant="primary" size="sm" @click="inviting = true">
          <GTIcon name="plus" size="sm" />
          {{ t('Invite member') }}
        </GTButton>
      </div>

      <!-- Whoever has only the members has no tabs. -->
      <component :is="admin ? GTTabs : 'div'" v-bind="admin ? tabs : {}">
        <template v-if="happened" #controls><ActivityFilters v-model="filter" :kinds="kinds" :members="people" /></template>
        <component :is="admin ? GTTabPanel : 'div'" id="members">
          <InvitationsPassOn v-if="invitations.passOn.value" :invitation="invitations.passOn.value" class="mem__gap" />

          <GTAlert v-if="!auth.enabled.value" variant="info" class="mem__gap">
            {{ t('Development mode has no sign-in, so there are no members. Every space is open to you.') }}
          </GTAlert>
          <GTAlert v-else-if="ws.org.value?.disabled" variant="warning" class="mem__gap">{{ disabledNote(t, ws.org.value.name) }}</GTAlert>
          <GTAlert v-else-if="failed" variant="error" class="mem__gap">{{ t('Could not load the members. Try again.') }}</GTAlert>
          <template v-else-if="list">
            <GTTable v-if="list.members?.length" class="mem__gap" :columns="columns" :rows="rows" :caption="t('Members')" responsive fit-labels>
              <template #cell-name="{ row }">
                <span class="mem__who" :class="{ 'mem__who--invited': invited(row) }">
                  <GTAvatar class="rz-initials" :name="(row as Row).name" :unknown="!!invited(row)" size="xs" decorative />
                  {{ (row as Row).name }}
                  <span v-if="(row as Row).disabled" class="mem__off">{{ t('Disabled') }}</span>
                </span>
              </template>
              <template #cell-email="{ value, row }">
                <span class="mem__mail">{{ value }}</span>
                <span v-if="invited(row) && notDelivered(invited(row)!)" class="mem__bad">{{ t('The email could not be delivered. Check the address.') }}</span>
              </template>
              <template #cell-action="{ row }">
                <template v-for="i in [invited(row)]" :key="i?.id">
                  <InvitationsActions v-if="i" :invitation="i" :busy="invitations.renewing.value" @renew="invitations.renew(i)" @withdraw="invitations.withdraw(i)" />
                </template>
                <span v-for="m in memberOf(row)" :key="m.personId" class="mem__acts">
                  <GTButton
                    variant="outlined"
                    size="sm"
                    :disabled="!!changing"
                    :aria-label="m.status === 'disabled' ? t('Enable {name}', { name: nameOf(m) }) : t('Disable {name}', { name: nameOf(m) })"
                    @click="setDisabled(m, m.status !== 'disabled')"
                  >
                    {{ m.status === 'disabled' ? t('Enable') : t('Disable') }}
                  </GTButton>
                  <GTButton variant="outlined" size="sm" :disabled="!!changing" @click="ask(m)">{{ t('Remove') }}</GTButton>
                </span>
              </template>
            </GTTable>
            <p v-else class="mem__gap mem__sub">
              {{ list.memberCount === 1 ? t('{n} member', { n: list.memberCount }) : t('{n} members', { n: list.memberCount }) }}.
              {{ t('Only an organisation admin sees who they are.') }}
              <OrganisationContacts v-if="ws.org.value" work :org-id="ws.org.value.id" />
            </p>
            <GTAlert v-if="invitations.failed.value" variant="error" class="mem__gap">
              {{ t('Could not load the invitations. Try again.') }}
            </GTAlert>
            <p v-if="list.members" class="mem__note">
              <GTIcon name="info-circle" size="sm" aria-hidden="true" />{{ t('A member\'s role per project is set in the project\'s settings') }}
            </p>
          </template>
          <OrganisationManage v-if="auth.enabled.value && ws.org.value && !ws.org.value.disabled" :org="ws.org.value" />
        </component>
        <GTTabPanel v-if="admin && ws.org.value" id="activity">
          <OrganisationWhatHappened :key="ws.org.value.id" :org="ws.org.value" :filter="filter" />
        </GTTabPanel>
      </component>
    </GTCard>
    <OrganisationRemoveDialog v-if="removing && ws.org.value" v-model:open="asking" :name="nameOf(removing)" :org="ws.org.value.name" :busy="!!changing" @confirm="remove" />
    <InvitationsInviteDialog v-if="admin && ws.org.value" v-model:open="inviting" :org="ws.org.value" :waiting="invitations.open.value" @sent="invitations.sent" @renew="invitations.renew" />
  </div>
</template>

<style scoped>
.mem__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}
.mem__h {
  margin: 0;
  font-size: 22px;
  line-height: 28px;
  font-weight: 500;
  color: var(--rz-text);
}
.mem__sub {
  margin: 0;
  color: var(--rz-text-muted);
}
.mem__gap {
  margin-top: 24px;
}
.mem__tabs :deep(.gt-tabs__panel) {
  padding-top: 12px;
}
.mem__tabs .mem__gap:first-child {
  margin-top: 0;
}
.mem__who {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.mem__who--invited {
  color: var(--rz-text-muted);
}
.mem__off {
  font-size: 13px;
  color: var(--rz-text-muted);
}
.mem__acts {
  display: flex;
  gap: 8px;
}
.mem__mail {
  font: 13px var(--rz-font-mono);
  overflow-wrap: anywhere;
}
.mem__bad {
  display: block;
  font-size: 13px;
  color: var(--rz-danger);
}
.mem__note {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 16px 0 0;
  font-size: 13px;
  color: var(--rz-text-muted);
}
</style>
