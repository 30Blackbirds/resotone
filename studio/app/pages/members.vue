<script setup lang="ts">
// Members: the people who have signed in to this space, and their roles, and
// the invitations still waiting for someone's first sign-in. An admin changes a
// role or invites someone here; the server checks that the caller is an admin.
import type { Invitation } from '~/composables/useResonans'
import { INVITE_DAYS, inviteLink, openInvitations } from '~/utils/invitations'

const { t } = useT()
const { listUsers, setUserRole, listInvitations, createInvitation, revokeInvitation } = useResonans()
const { data: users, error, refresh } = await useAsyncData('members', () => listUsers())
const {
  data: invitations,
  error: inviteError,
  refresh: refreshInvites,
} = await useAsyncData('invitations', () => listInvitations().then(openInvitations))

const ROLES = ['viewer', 'editor', 'publisher', 'admin'] as const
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

// The server says why it refused (an open invitation, a member already has the
// address); show that rather than the bare status.
const reason = (e: unknown) => (e as { data?: { error?: string } }).data?.error ?? (e as Error).message

// --- Invitations ---
const showForm = ref(false)
const email = ref('')
const role = ref<(typeof ROLES)[number]>('editor')
const days = ref<number>(14)
const inviteMsg = ref('')
const link = ref('')
const copied = ref(false)

const fmt = (iso: string) => new Date(iso).toLocaleDateString()
function detail(i: Invitation) {
  const when = i.status === 'expired' ? t('expired {date}', { date: fmt(i.expiresAt) }) : t('expires {date}', { date: fmt(i.expiresAt) })
  return `${roleLabel(i.role)} · ${when}`
}

async function invite() {
  inviteMsg.value = ''
  if (!email.value.trim()) return
  try {
    await createInvitation({ email: email.value.trim(), role: role.value, expiresInDays: days.value })
    link.value = inviteLink(window.location.origin)
    copied.value = false
    email.value = ''
    showForm.value = false
    await refreshInvites()
  } catch (e) {
    inviteMsg.value = t('Error: {message}', { message: reason(e) })
  }
}

async function copy() {
  try {
    await navigator.clipboard.writeText(link.value)
    copied.value = true
  } catch {
    copied.value = false
  }
}

async function revoke(i: Invitation) {
  if (!confirm(t('Withdraw the invitation for {email}?', { email: i.email }))) return
  inviteMsg.value = ''
  try {
    await revokeInvitation(i.id)
    await refreshInvites()
  } catch (e) {
    inviteMsg.value = t('Error: {message}', { message: reason(e) })
  }
}
</script>

<template>
  <div style="max-width: 680px">
    <SettingsTabs />

    <div v-if="link" class="rz-secret" role="status">
      <span class="rz-secret__head">{{ t('Invitation saved. Send this link to the person you invited:') }}</span>
      <div style="display: flex; flex-wrap: wrap; gap: 8px; align-items: center">
        <code>{{ link }}</code>
        <button type="button" class="rz-btn rz-btn--gold" @click="copy">{{ copied ? t('Copied') : t('Copy') }}</button>
      </div>
      <span class="rz-field__hint">{{ t('They get the role when they sign in with the invited email address.') }}</span>
    </div>

    <section>
      <div class="rz-sechead">
        <h2>{{ t('Members') }}</h2>
        <span class="rz-field__hint" role="status">{{ msg }}</span>
        <button type="button" class="rz-btn rz-btn--primary" @click="showForm = !showForm">{{ t('Invite') }}</button>
      </div>
      <form v-if="showForm" class="rz-row" style="align-items: flex-end; flex-wrap: wrap" @submit.prevent="invite">
        <label class="rz-row__main" style="gap: 4px">
          <span class="rz-field__hint">{{ t('Email') }}</span>
          <input v-model="email" class="rz-input" type="email" required autocomplete="off" :placeholder="t('name@example.com')">
        </label>
        <label style="display: flex; flex-direction: column; gap: 4px">
          <span class="rz-field__hint">{{ t('Role') }}</span>
          <select v-model="role" class="rz-select">
            <option v-for="r in ROLES" :key="r" :value="r">{{ roleLabel(r) }}</option>
          </select>
        </label>
        <label style="display: flex; flex-direction: column; gap: 4px">
          <span class="rz-field__hint">{{ t('Valid for') }}</span>
          <select v-model.number="days" class="rz-select">
            <option v-for="d in INVITE_DAYS" :key="d" :value="d">{{ t('{count} days', { count: d }) }}</option>
          </select>
        </label>
        <button type="submit" class="rz-btn rz-btn--primary">{{ t('Send invitation') }}</button>
      </form>
      <p v-if="inviteMsg" class="rz-field__hint" style="color: var(--rz-danger)">{{ inviteMsg }}</p>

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

    <section v-if="inviteError || (invitations && invitations.length)" style="margin-top: 24px">
      <div class="rz-sechead">
        <h2>{{ t('Invitations') }}</h2>
      </div>
      <p v-if="inviteError" class="rz-field__hint" style="color: var(--rz-danger)">
        {{ t('Could not load invitations: {message}', { message: inviteError.message }) }}
      </p>
      <div v-for="i in invitations || []" :key="i.id" class="rz-row" :style="i.status === 'expired' ? 'opacity: 0.6' : ''">
        <span class="rz-row__tile" aria-hidden="true">{{ i.email.slice(0, 1) }}</span>
        <div class="rz-row__main">
          <span class="rz-row__name">{{ i.email }}</span>
          <span class="rz-row__detail">{{ detail(i) }}</span>
        </div>
        <button type="button" class="rz-btn rz-btn--revoke" @click="revoke(i)">{{ t('Withdraw') }}</button>
      </div>
    </section>

    <p class="rz-field__hint" style="margin-top: 16px">
      {{ t('Invite someone by email, or let them sign in first and give them a role here. Resotone sends no email: copy the link and send it yourself.') }}
    </p>
  </div>
</template>
