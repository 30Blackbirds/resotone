<script setup lang="ts">
// The person's own pending invitations (US-R037, US-R009). Accepting goes to
// what the invitation gives; declining closes it and changes nothing else.
import { GTAvatar, GTButton, GTModal, useToast } from '@grundtone/vue'
import type { OrgInvitation } from '~/composables/useResonans'
import { grantList } from '~/utils/invitations'
import { orgRoleLabel } from '~/utils/workspace'

const { t } = useT()
const shell = useShell()
const ws = useWorkspace()
const { arrive } = useArrival()
const toast = useToast()

const list = computed(() => ws.me.value?.invitations ?? [])
const open = computed(() => shell.dialog.value === 'invitations')
/** The invitation being answered. */
const answering = ref('')
const gives = (i: OrgInvitation) => grantList(t, i.grants) || orgRoleLabel(t, i.orgRole)

function refusal(e: unknown): string {
  if (errorCode(e) === 'too_many_organisations') return t('You are already in as many organisations as one person can be.')
  const status = errorStatus(e)
  return status === 404 || status === 409 ? t('This invitation is no longer open.') : t('Something went wrong. Try again.')
}

/** Sends the answer; false when it was refused, and says so. */
async function answer(i: OrgInvitation, send: () => Promise<void>) {
  answering.value = i.id
  try {
    await send()
  } catch (e) {
    toast.error(refusal(e))
    await ws.loadMe()
  } finally {
    answering.value = ''
  }
}

const accept = (i: OrgInvitation) =>
  answer(i, async () => {
    const joined = await useResonans().acceptPending(i.id)
    shell.dialog.value = null
    await arrive([joined])
  })

const decline = (i: OrgInvitation) =>
  answer(i, async () => {
    await useResonans().declinePending(i.id)
    toast.success(t('Invitation declined'))
    await ws.loadMe()
    if (!list.value.length) shell.dialog.value = null
  })
</script>

<template>
  <GTModal :open="open" :title="t('Invitations')" :close-label="t('Close')" @update:open="(v: boolean) => !v && (shell.dialog.value = null)">
    <p class="inv__lead">{{ t('You are invited to join these organisations') }}</p>
    <ul class="inv__list">
      <li v-for="i in list" :key="i.id" class="inv__row">
        <GTAvatar :name="i.orgName" size="sm" shape="square" decorative />
        <div class="inv__main">
          <div class="inv__org">{{ i.orgName }}</div>
          <div class="inv__what">{{ gives(i) }}</div>
        </div>
        <GTButton variant="secondary" size="sm" :disabled="!!answering" :aria-label="t('Decline the invitation to {org}', { org: i.orgName ?? '' })" @click="decline(i)">
          {{ t('Decline') }}
        </GTButton>
        <GTButton variant="primary" size="sm" :disabled="!!answering" :aria-label="t('Accept the invitation to {org}', { org: i.orgName ?? '' })" @click="accept(i)">
          {{ t('Accept') }}
        </GTButton>
      </li>
    </ul>
  </GTModal>
</template>

<style scoped>
.inv__lead {
  margin: 0 0 8px;
  color: var(--rz-text-muted);
}
.inv__list {
  list-style: none;
  margin: 0;
  padding: 0;
}
.inv__row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 0;
}
.inv__row + .inv__row {
  border-top: 1px solid var(--rz-border);
}
.inv__main {
  flex: 1;
  min-width: 0;
  padding: 0 4px;
}
.inv__org {
  font-weight: 500;
  color: var(--rz-text);
}
.inv__what {
  font-size: 13px;
  color: var(--rz-text-muted);
}
</style>
