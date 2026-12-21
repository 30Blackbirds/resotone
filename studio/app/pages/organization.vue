<script setup lang="ts">
// The organisation's members (US-R100): who is in it, with their role there
// and in its projects. An organisation admin sees everyone; a member sees how
// many there are. A normal page, not an overlay. In dev mode there is no
// sign-in, so there are no members to show.
import { GTAlert, GTCard, GTTable } from '@grundtone/vue'
import type { OrgMemberList } from '~/composables/useResonans'

const { t } = useT()
const auth = useAuth()
const ws = useWorkspace()

const list = ref<OrgMemberList | null>(null)
const failed = ref(false)
watch(
  () => ws.org.value?.id,
  async (id) => {
    list.value = null
    failed.value = false
    if (!auth.enabled.value || !id) return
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
])
const rows = computed(() =>
  (list.value?.members ?? []).map((m) => ({
    name: m.displayName || m.email || '',
    email: m.email ?? '',
    role: m.role === 'owner' ? t('Owner') : m.role === 'admin' ? t('Admin') : t('Member'),
    projects: m.projects.length ? m.projects.map((p) => `${p.name}, ${p.role}`).join('; ') : t('None'),
  })),
)
</script>

<template>
  <div class="rz-desk__page">
    <GTCard variant="window" :title="t('{org} members', { org: ws.org.value?.name || '' })" class="rz-win">
      <h1 class="mem__h">{{ t('Members') }}</h1>
      <p class="mem__sub">{{ t('Everyone in {org}, and what they may do', { org: ws.org.value?.name || '' }) }}</p>

      <GTAlert v-if="!auth.enabled.value" variant="info" class="mem__gap">
        {{ t('Development mode has no sign-in, so there are no members. Every space is open to you.') }}
      </GTAlert>
      <GTAlert v-else-if="failed" variant="error" class="mem__gap">{{ t('Could not load the members. Try again.') }}</GTAlert>
      <template v-else-if="list">
        <GTTable v-if="list.members?.length" class="mem__gap" :columns="columns" :rows="rows" :caption="t('Members')" />
        <p v-else class="mem__gap mem__sub">
          {{ list.memberCount === 1 ? t('{n} member', { n: list.memberCount }) : t('{n} members', { n: list.memberCount }) }}.
          {{ t('Only an organisation admin sees who they are.') }}
        </p>
      </template>
    </GTCard>
  </div>
</template>

<style scoped>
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
</style>
