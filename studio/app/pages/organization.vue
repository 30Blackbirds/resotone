<script setup lang="ts">
// The organisation's members (US-R027): who is in it, with their role there
// and in its projects, and who is invited (US-R036). An organisation admin sees
// everyone and invites more (US-R035); a member sees how many there are. A
// normal page, not an overlay. In dev mode there is no sign-in, so there are
// no members to show.
import { GTAlert, GTAvatar, GTButton, GTCard, GTIcon, GTTable } from '@grundtone/vue'
import type { OrgInvitation, OrgMemberList } from '~/composables/useResonans'
import { grantList } from '~/utils/invitations'
import { orgRoleLabel } from '~/utils/workspace'

const { t } = useT()
const auth = useAuth()
const ws = useWorkspace()

/** Whether the person runs the organisation: sees its members and invites. */
const admin = computed(() => auth.enabled.value && !!ws.org.value && ws.org.value.role !== 'member')
const invitations = useInvitations(() => (admin.value ? ws.org.value?.id : undefined))
const inviting = ref(false)

const list = ref<OrgMemberList | null>(null)
const failed = ref(false)
watch(
  () => ws.org.value?.id,
  async (id) => {
    list.value = null
    failed.value = false
    invitations.passOn.value = null
    if (!auth.enabled.value || !id) return
    void invitations.load()
    try {
      list.value = await useResonans().orgMembers(id)
    } catch {
      failed.value = true
    }
  },
  { immediate: true },
)

const columns = computed(() => [
  { key: 'name', label: t('Name') },
  { key: 'email', label: t('Email') },
  { key: 'role', label: t('Role in organisation') },
  { key: 'projects', label: t('Projects') },
  ...(invitations.open.value.length ? [{ key: 'action', label: t('Invitation'), width: '120px' }] : []),
])
/** What someone reaches: an owner or admin every project. */
const reach = (role: string, grants: Parameters<typeof grantList>[1]) =>
  role === 'member' ? grantList(t, grants) || t('None') : t('All')
const waiting = (i: OrgInvitation) =>
  i.status === 'expired' ? t('Invitation expired') : i.status === 'declined' ? t('Invitation declined') : t('Invited')

interface Row extends Record<string, unknown> {
  name: string
  invitation?: OrgInvitation
}
const rows = computed<Row[]>(() => [
  ...(list.value?.members ?? []).map((m) => ({
    name: m.displayName || m.email || '',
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
</script>

<template>
  <div class="rz-desk__page">
    <GTCard variant="window" :title="t('{org} members', { org: ws.org.value?.name || '' })" class="rz-win">
      <div class="mem__head">
        <div>
          <h1 class="mem__h">{{ t('Members') }}</h1>
          <p class="mem__sub">{{ t('Everyone in {org}, and what they may do', { org: ws.org.value?.name || '' }) }}</p>
        </div>
        <GTButton v-if="admin" variant="primary" size="sm" @click="inviting = true">
          <GTIcon name="plus" size="sm" />
          {{ t('Invite member') }}
        </GTButton>
      </div>

      <InvitationsPassOn v-if="invitations.passOn.value" :invitation="invitations.passOn.value" class="mem__gap" />

      <GTAlert v-if="!auth.enabled.value" variant="info" class="mem__gap">
        {{ t('Development mode has no sign-in, so there are no members. Every space is open to you.') }}
      </GTAlert>
      <GTAlert v-else-if="failed" variant="error" class="mem__gap">{{ t('Could not load the members. Try again.') }}</GTAlert>
      <template v-else-if="list">
        <GTTable v-if="list.members?.length" class="mem__gap" :columns="columns" :rows="rows" :caption="t('Members')">
          <template #cell-name="{ row }">
            <span class="mem__who" :class="{ 'mem__who--invited': invited(row) }">
              <GTAvatar v-bind="invited(row) ? { initials: '?' } : { name: (row as Row).name }" size="xs" decorative />
              {{ (row as Row).name }}
            </span>
          </template>
          <template #cell-email="{ value }"><span class="mem__mail">{{ value }}</span></template>
          <template #cell-action="{ row }">
            <template v-for="i in [invited(row)]" :key="i?.id">
              <InvitationsWithdraw v-if="i?.status === 'pending'" :invitation="i" @withdraw="invitations.withdraw(i)" />
              <GTButton v-else-if="i" variant="outlined" size="sm" @click="invitations.renew(i)">{{ t('Renew') }}</GTButton>
            </template>
          </template>
        </GTTable>
        <p v-else class="mem__gap mem__sub">
          {{ list.memberCount === 1 ? t('{n} member', { n: list.memberCount }) : t('{n} members', { n: list.memberCount }) }}.
          {{ t('Only an organisation admin sees who they are.') }}
        </p>
        <GTAlert v-if="invitations.failed.value" variant="error" class="mem__gap">
          {{ t('Could not load the invitations. Try again.') }}
        </GTAlert>
        <p v-if="list.members" class="mem__note">
          <GTIcon name="info-circle" size="sm" aria-hidden="true" />{{ t('A member\'s role per project is set in the project\'s settings') }}
        </p>
      </template>
    </GTCard>
    <InvitationsInviteDialog v-if="admin && ws.org.value" v-model:open="inviting" :org="ws.org.value" @sent="invitations.sent" />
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
.mem__who {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
/* The design's outlined circle; dashed while someone is only invited. */
.mem__who :deep(.gt-avatar) {
  background: var(--rz-surface);
  border: 1px solid var(--rz-ink);
  font: 600 10px var(--rz-font-mono);
}
.mem__who--invited {
  color: var(--rz-text-muted);
}
.mem__who--invited :deep(.gt-avatar) {
  border-style: dashed;
}
.mem__mail {
  font: 13px var(--rz-font-mono);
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
