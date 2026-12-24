<script setup lang="ts">
// Members: the people who have signed in to this space, and their roles, and
// the invitations to it that wait. An admin changes a role or invites someone
// here; an invitation goes through the project's organisation, which sends
// the mail (US-R035). The server checks that the caller is an admin.
import { GTButton } from '@grundtone/vue'
import type { OrgInvitation } from '~/composables/useResonans'
import { GIVEN_ROLES as ROLES } from '~/utils/workspace'

const { t } = useT()
const auth = useAuth()
const ws = useWorkspace()
const { listUsers, setUserRole } = useResonans()
const { data: users, error, refresh } = await useAsyncData('members', () => listUsers())
const roleLabel = (role: string) =>
  ({ viewer: t('Can read'), editor: t('Can edit'), publisher: t('Can publish'), admin: t('Admin'), none: t('No role') })[role] ?? role

const msg = ref('')
async function changeRole(id: string, role: string) {
  msg.value = ''
  try {
    await setUserRole(id, role)
    await refresh()
    msg.value = t('Saved')
  } catch (e) {
    msg.value = t('Error: {message}', { message: (e as Error).message })
  }
}

// --- Invitations ---
/** The project, when people can be invited to it: dev mode has no sign-in. */
const project = computed(() => (auth.enabled.value ? ws.project.value : null))
const invitations = useInvitations(() => project.value?.orgId, () => project.value?.id)
const inviting = ref(false)
watch(() => project.value?.id, () => void invitations.load(), { immediate: true })

const fmt = (iso: string) => new Date(iso).toLocaleDateString()
function detail(i: OrgInvitation) {
  const role = roleLabel(i.grants.find((g) => g.projectId === project.value?.id)?.role ?? '')
  if (i.status === 'declined') return `${role} · ${t('Invitation declined')}`
  const date = fmt(i.expiresAt)
  return `${role} · ${i.status === 'expired' ? t('expired {date}', { date }) : t('expires {date}', { date })}`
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
      <p v-if="error" class="rz-field__hint" style="color: var(--rz-danger)">
        {{ t('Could not load members: {message}', { message: error.message }) }}
      </p>
      <p v-else-if="users && !users.length" class="rz-field__hint">{{ t('Nobody has signed in yet.') }}</p>
      <div v-for="u in users || []" :key="u.id" class="rz-row">
        <span class="rz-row__tile" aria-hidden="true">{{ (u.displayName || u.email || '?').slice(0, 1) }}</span>
        <div class="rz-row__main">
          <span class="rz-row__name">{{ u.displayName || u.email }}</span>
          <span class="rz-row__detail">{{ u.email }}<template v-if="u.status !== 'active'"> · {{ u.status }}</template></span>
        </div>
        <label class="rz-field__hint" style="display: flex; align-items: center; gap: 8px">
          <span class="rz-visually-hidden">{{ t('Role for {name}', { name: u.displayName || u.email || '' }) }}</span>
          <select class="rz-select" :value="u.role" @change="changeRole(u.id, ($event.target as HTMLSelectElement).value)">
            <option v-if="u.role === 'none'" value="none" disabled>{{ roleLabel('none') }}</option>
            <option v-for="r in ROLES" :key="r" :value="r">{{ roleLabel(r) }}</option>
          </select>
        </label>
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
        </div>
        <InvitationsWithdraw v-if="i.status === 'pending'" :invitation="i" @withdraw="invitations.withdraw(i)" />
        <GTButton v-else variant="outlined" size="sm" @click="invitations.renew(i)">{{ t('Renew') }}</GTButton>
      </div>
    </section>

    <p v-if="project" class="rz-field__hint" style="margin-top: 16px">
      {{ t('Invite someone by email, or let them sign in first and give them a role here.') }}
    </p>
    <InvitationsInviteDialog v-if="project && ws.org.value" v-model:open="inviting" :org="ws.org.value" :project="project" @sent="invitations.sent" />
  </div>
</template>
