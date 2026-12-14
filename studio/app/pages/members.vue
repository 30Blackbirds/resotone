<script setup lang="ts">
// Members: the people who have signed in to this space, and their roles. An
// admin changes a role here; the server checks that the caller is an admin.
const { t } = useT()
const { listUsers, setUserRole } = useResonans()
const { data: users, error, refresh } = await useAsyncData('members', () => listUsers())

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
</script>

<template>
  <div style="max-width: 680px">
    <SettingsTabs />
    <section>
      <div class="rz-sechead">
        <h2>{{ t('Members') }}</h2>
        <span class="rz-field__hint" role="status">{{ msg }}</span>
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
    <p class="rz-field__hint" style="margin-top: 16px">
      {{ t('People appear here after their first sign-in. Invitations are not built yet.') }}
    </p>
  </div>
</template>
