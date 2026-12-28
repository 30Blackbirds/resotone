<script setup lang="ts">
// Members: the people who can open this project, their role and whether it
// comes from the organisation (US-R050), and the invitations to it that wait.
// An admin changes a role or invites someone here; an invitation goes through the project's organisation, which sends
// the mail (US-R035). The server checks that the caller is an admin.
import { GTIcon, GTOverflowMenu, type OverflowMenuItem } from '@grundtone/vue'
import type { OrgInvitation } from '~/composables/useResonans'
import type { ProjectMember } from '~/composables/useOrganisations'
import { notDelivered } from '~/utils/invitations'
import { changeRefusal } from '~/utils/organisations'
import { GIVEN_ROLES as ROLES, projectRoleLabel, projectRoleNote } from '~/utils/workspace'

const { t, date } = useT()
const auth = useAuth()
const ws = useWorkspace()
const api = useOrganisations()
/** The project, when it can have members: dev mode has no sign-in. */
const project = computed(() => (auth.enabled.value ? ws.project.value : null))
const members = ref<ProjectMember[]>([])
const failed = ref(false)
async function load() {
  const id = project.value?.id
  failed.value = false
  if (!id) return
  try {
    const list = await api.projectMembers(id)
    if (project.value?.id === id) members.value = list
  } catch {
    if (project.value?.id === id) failed.value = true
  }
}

/** The roles to give, each with what it can do (US-R050). */
const rolesFor = (current: string): OverflowMenuItem[] =>
  ROLES.map((r) => ({ value: r, label: projectRoleLabel(t, r), description: projectRoleNote(t, r), current: r === current }))

const msg = ref('')
async function changeRole(id: string, role: string) {
  msg.value = ''
  const p = project.value
  if (!p) return
  try {
    await api.setProjectRole(p.id, id, role)
    msg.value = t('Saved')
  } catch (e) {
    msg.value = changeRefusal(t, e)
  }
  await load()
}

// --- Invitations ---
const invitations = useInvitations(() => project.value?.orgId, () => project.value?.id)
const inviting = ref(false)
watch(
  () => project.value?.id,
  () => {
    members.value = []
    void load()
    void invitations.load()
  },
  { immediate: true },
)

function detail(i: OrgInvitation) {
  const role = projectRoleLabel(t, i.grants.find((g) => g.projectId === project.value?.id)?.role ?? '')
  if (i.status === 'declined') return `${role} · ${t('Invitation declined')}`
  const on = date(i.expiresAt)
  return `${role} · ${i.status === 'expired' ? t('expired {date}', { date: on }) : t('expires {date}', { date: on })}`
}
</script>

<template>
  <div style="max-width: 680px">
    <SettingsTabs />

    <InvitationsPassOn v-if="invitations.passOn.value" :invitation="invitations.passOn.value" />

    <section>
      <div class="rz-sechead">
        <h2>{{ t('Members') }}</h2>
        <span class="rz-field__hint" role="status">{{ msg }}</span>
        <button v-if="project" type="button" class="rz-btn rz-btn--primary" @click="inviting = true">{{ t('Invite to project') }}</button>
      </div>
      <p v-if="failed" class="rz-field__hint" style="color: var(--rz-danger)">{{ t('Could not load the members. Try again.') }}</p>
      <p v-else-if="!auth.enabled.value" class="rz-field__hint">{{ t('Development mode has no sign-in, so there are no members. Every space is open to you.') }}</p>
      <div v-for="u in members" :key="u.personId" class="rz-row">
        <span class="rz-row__tile" aria-hidden="true">{{ (u.displayName || u.email || '?').slice(0, 1) }}</span>
        <div class="rz-row__main">
          <span class="rz-row__name">{{ u.displayName || u.email }}</span>
          <span class="rz-row__detail">{{ u.email }}<template v-if="u.status === 'disabled'"> · {{ t('Disabled') }}</template></span>
        </div>
        <span v-if="u.via === 'organisation'" class="rz-row__detail">{{ projectRoleLabel(t, u.role) }}, {{ t('through the organisation') }}</span>
        <GTOverflowMenu v-else class="mr" align="right" :items="rolesFor(u.role)" @select="(r: OverflowMenuItem) => { if (r.value !== u.role) changeRole(u.personId, r.value!) }">
          <template #trigger>
            <span class="mr__trigger"><span class="rz-visually-hidden">{{ t('Role for {name}', { name: u.displayName || u.email || '' }) }}: </span>{{ projectRoleLabel(t, u.role) }}<GTIcon name="chevron-down" size="sm" aria-hidden="true" /></span>
          </template>
        </GTOverflowMenu>
      </div>
    </section>

    <section v-if="invitations.failed.value || invitations.open.value.length" style="margin-top: 24px">
      <div class="rz-sechead">
        <h2>{{ t('Invitations') }}</h2>
      </div>
      <p v-if="invitations.failed.value" class="rz-field__hint" style="color: var(--rz-danger)">
        {{ t('Could not load the invitations. Try again.') }}
      </p>
      <div v-for="i in invitations.open.value" :key="i.id" class="rz-row" :style="i.status === 'pending' ? '' : 'opacity: 0.6'">
        <span class="rz-row__tile" aria-hidden="true">{{ i.email.slice(0, 1) }}</span>
        <div class="rz-row__main">
          <span class="rz-row__name">{{ i.email }}</span>
          <span class="rz-row__detail">{{ detail(i) }}</span>
          <span v-if="notDelivered(i)" class="rz-row__detail" style="color: var(--rz-danger)">{{ t('The email could not be delivered. Check the address.') }}</span>
        </div>
        <InvitationsActions :invitation="i" :busy="invitations.renewing.value" @renew="invitations.renew(i)" @withdraw="invitations.withdraw(i)" />
      </div>
    </section>

    <p v-if="project" class="rz-field__hint" style="margin-top: 16px">
      {{ t('Invite someone by email, or let them sign in first and give them a role here.') }}
    </p>
    <InvitationsInviteDialog v-if="project && ws.org.value" v-model:open="inviting" :org="ws.org.value" :project="project" @sent="invitations.sent" />
  </div>
</template>

<style scoped>
/* The button looks like the other fields that open a list. */
.mr :deep(.gt-overflow-menu__trigger) { width: auto; height: auto; min-height: 40px; padding: 8px 12px; border: 1px solid var(--rz-border-strong); border-radius: var(--rz-radius); background: var(--rz-bg); color: var(--rz-text); }
.mr__trigger { display: flex; align-items: center; gap: 8px; }
</style>
