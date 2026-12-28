<script setup lang="ts">
// An invitation link lands here (/invite#<token>). Holding the link is the
// right to see the invitation and to decline it; accepting needs a session
// for the invited address: sign in, create the account, or single sign-on.
//
// The token is kept in this tab's sessionStorage while the person signs in, so
// a single sign-on round trip (which loses the #fragment) comes back to it.
import { GTAlert, GTAvatar, GTButton, GTDivider, GTSummaryItem, GTSummaryList } from '@grundtone/vue'
import type { OrgInvitation } from '~/composables/useResonans'

definePageMeta({ bare: true })

/** The invitation as its link shows it. */
type Invitation = OrgInvitation & { inviterName?: string }

const KEY = 'resotone-invitation'
const { t } = useT()
const auth = useAuth()
const { config, loadConfig } = useAccounts()
const { acceptInvitation } = useResonans()
const { arrive } = useArrival()

const token = ref('')
const invitation = ref<Invitation | null>(null)
const failed = ref('')
const step = ref<'view' | 'sign-in' | 'sign-up' | 'declined'>('view')
const busy = ref(false)
// Whether someone was signed in when the page opened. Signing in or creating
// the account below changes auth.user, and must not swap the form away
// before it has said what happened.
const signedInAtStart = ref(false)

const roleLabel = (role: string) =>
  ({ viewer: t('a reader'), reviewer: t('a reviewer'), editor: t('an editor'), publisher: t('a publisher'), admin: t('an admin') })[role] ?? role

onMounted(async () => {
  token.value = takeLinkToken() || sessionStorage.getItem(KEY) || ''
  if (!token.value) {
    failed.value = t('This link is not valid. Check that you opened the whole link from the email.')
    return
  }
  sessionStorage.setItem(KEY, token.value)
  try {
    signedInAtStart.value = !!(await auth.refresh())
  } catch {
    // Not knowing who is signed in only means offering sign-in.
  }
  await loadConfig()
  const res = await $fetch.raw<Invitation>(`/auth/invitation/${token.value}`, { ignoreResponseError: true })
  if (res.ok && res._data) invitation.value = res._data
  else failed.value = t('This invitation does not exist or has expired.')
})

const org = computed(() => invitation.value?.orgName || t('the organisation'))
const pending = computed(() => invitation.value?.status === 'pending')
const statusText = computed(() => {
  switch (invitation.value?.status) {
    case 'accepted':
      return t('This invitation was already accepted.')
    case 'declined':
      return t('This invitation was declined.')
    case 'revoked':
      return t('This invitation was withdrawn.')
    default:
      return t('This invitation has expired. Ask for a new one.')
  }
})
const lead = computed(() => {
  const inv = invitation.value
  if (!inv || !pending.value) return ''
  const inviter = inv.inviterName || t('Someone')
  const only = inv.grants.length === 1 ? inv.grants[0]! : null
  if (only) {
    return t('{inviter} invited you to edit {project} as {role}.', {
      inviter,
      project: only.projectName || t('a project'),
      role: roleLabel(only.role),
    })
  }
  return t('{inviter} invited you to join {org}.', { inviter, org: org.value })
})
// Signed in as someone else: accepting would fail, so say so up front.
const otherPerson = computed(
  () => !!auth.user.value?.email && !!invitation.value && auth.user.value.email.toLowerCase() !== invitation.value.email.toLowerCase(),
)

async function accept() {
  busy.value = true
  failed.value = ''
  try {
    const joined = await acceptInvitation(token.value)
    sessionStorage.removeItem(KEY)
    await arrive([joined])
  } catch {
    failed.value = t('The invitation could not be accepted. It may be for another address, or no longer open.')
  } finally {
    busy.value = false
  }
}

async function decline() {
  busy.value = true
  const res = await $fetch.raw(`/auth/invitation/${token.value}/decline`, { method: 'POST', ignoreResponseError: true })
  busy.value = false
  if (res.ok) {
    sessionStorage.removeItem(KEY)
    step.value = 'declined'
  } else {
    failed.value = t('The invitation could not be declined. Try again.')
  }
}

function singleSignOn() {
  auth.signIn('/invite')
}

// After creating the account with the invitation, it is already accepted.
async function created() {
  sessionStorage.removeItem(KEY)
  const { orgId, grants } = invitation.value!
  await arrive([{ orgId, granted: grants }])
}

/** Comes back to the invitation, which the tab keeps, as someone else: the
 *  provider asks who, or where it cannot, this session ends first. */
async function switchAccount() {
  if (auth.canSwitch.value) return auth.switchProject('/invite')
  busy.value = true
  failed.value = ''
  try {
    await auth.signOut('/invite')
  } catch {
    failed.value = t('Logout failed. You are still logged in.')
    busy.value = false
  }
}
</script>

<template>
  <AuthFrame v-if="step === 'declined'" :heading="t('Invitation declined')" :lead="t('Nobody was added. You can close this window.')" />

  <AuthFrame v-else-if="!invitation" :heading="t('Invitation')">
    <GTAlert v-if="failed" variant="error" role="alert">{{ failed }}</GTAlert>
  </AuthFrame>

  <AuthFrame v-else :heading="t('Join {org}', { org })" :lead="lead">
    <div class="iv__org">
      <GTAvatar :name="org" size="sm" decorative />
      <div>
        <div class="iv__name">{{ org }}</div>
        <div class="iv__email">{{ invitation.email }}</div>
      </div>
    </div>
    <GTSummaryList v-if="invitation.grants.length > 1" variant="borderless" class="iv__grants">
      <GTSummaryItem v-for="g in invitation.grants" :key="g.projectId" :label="g.projectName || t('a project')">
        {{ roleLabel(g.role) }}
      </GTSummaryItem>
    </GTSummaryList>

    <GTAlert v-if="!pending" variant="info">{{ statusText }}</GTAlert>
    <GTAlert v-if="failed" variant="error" role="alert" class="iv__alert">{{ failed }}</GTAlert>

    <template v-if="pending">
      <template v-if="signedInAtStart">
        <GTAlert v-if="otherPerson" variant="warning" class="iv__alert">
          {{ t('You are signed in as {email}. This invitation is for {invited}.', { email: auth.user.value?.email ?? '', invited: invitation.email }) }}
        </GTAlert>
        <GTButton v-if="otherPerson" variant="primary" block :loading="busy" @click="switchAccount">{{ t('Switch account') }}</GTButton>
        <GTButton v-else variant="primary" block :loading="busy" @click="accept">{{ t('Accept') }}</GTButton>
      </template>

      <template v-else-if="step === 'sign-in'">
        <AuthSignInForm :email="invitation.email" lock-email :submit-label="t('Sign in and accept')" next="/invite" @signed-in="accept" />
        <p v-if="config?.accounts" class="iv__switch">
          {{ t('New here?') }} <GTButton variant="link" @click="step = 'sign-up'">{{ t('Create an account') }}</GTButton>
        </p>
      </template>

      <template v-else-if="step === 'sign-up'">
        <AuthSignUpForm :invitation="token" :email="invitation.email" @signed-in="created" />
        <p class="iv__switch">
          {{ t('Already have an account?') }} <GTButton variant="link" @click="step = 'sign-in'">{{ t('Sign in') }}</GTButton>
        </p>
      </template>

      <template v-else>
        <GTButton v-if="config?.accounts" variant="primary" block @click="step = 'sign-in'">{{ t('Accept and sign in') }}</GTButton>
        <template v-if="config?.sso">
          <GTDivider v-if="config?.accounts" spacing="md" :label="t('or')" />
          <GTButton :variant="config?.accounts ? 'outlined' : 'primary'" block @click="singleSignOn">
            {{ config?.ssoName ? t('Continue with {name}', { name: config.ssoName }) : t('Continue with single sign-on') }}
          </GTButton>
        </template>
      </template>
    </template>

    <template v-if="pending" #foot>
      {{ t('Not you?') }} <GTButton variant="link" :disabled="busy" @click="decline">{{ t('Decline') }}</GTButton>
    </template>
  </AuthFrame>
</template>

<style scoped>
.iv__org {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 0 0 16px;
  padding: 12px 16px;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
}
.iv__name {
  font-weight: 500;
}
.iv__email {
  color: var(--rz-text-muted);
  font-family: var(--rz-font-mono);
  font-size: 12px;
  overflow-wrap: anywhere;
}
.iv__grants {
  margin: 0 0 16px;
}
.iv__alert {
  margin: 0 0 16px;
}
.iv__switch {
  margin: 16px 0 0;
  color: var(--rz-text-muted);
  font-size: 13px;
  text-align: center;
}
</style>
