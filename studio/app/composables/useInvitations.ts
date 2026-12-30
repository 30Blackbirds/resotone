// The invitations of one organisation, for its Members page and, limited to
// one project, for the project's: what waits, withdrawing it and sending it
// again (US-R035, US-R036).
import { useToast } from '@grundtone/vue'
import type { OrgInvitation, SentInvitation } from '~/composables/useResonans'
import { inviteRefusal, mailUnderway, openInvitations, renewal } from '~/utils/invitations'

export function useInvitations(orgId: () => string | undefined, projectId: () => string | undefined = () => undefined) {
  const { t } = useT()
  const toast = useToast()
  const api = useResonans()

  const all = ref<OrgInvitation[]>([])
  const failed = ref(false)
  const open = computed(() => openInvitations(all.value, projectId()))
  /** The invitation whose link the inviter must pass on: no mail was sent. */
  const passOn = ref<SentInvitation | null>(null)

  async function read(org: string) {
    const list = await api.listInvitations(org)
    if (orgId() === org) all.value = list
  }
  async function load() {
    const org = orgId()
    all.value = []
    failed.value = false
    if (!org) return
    try {
      await read(org)
    } catch {
      failed.value = true
    }
  }
  // Whether the mail of a new one could be delivered shows after a while.
  useReread(
    () => open.value.filter(mailUnderway).map((i) => i.id).join(),
    () => read(orgId()!).catch(() => {}),
  )

  /** An invitation was made: says so, or shows its link to pass on. */
  async function sent(i: SentInvitation) {
    passOn.value = i.link ? i : null
    if (i.mailed) toast.success(t('Invitation sent'))
    await load()
  }

  async function withdraw(i: OrgInvitation) {
    try {
      await api.revokeInvitation(i.orgId, i.id)
      if (passOn.value?.id === i.id) passOn.value = null
      toast.success(t('Invitation withdrawn'))
    } catch {
      toast.error(t('The invitation could not be withdrawn. Try again.'))
    }
    await load()
  }

  /** Set while an invitation is sent again, so a second click sends no other. */
  const renewing = ref(false)
  async function renew(i: OrgInvitation) {
    if (renewing.value) return
    renewing.value = true
    try {
      await sent(await api.createInvitation(i.orgId, renewal(i)))
      for (const g of i.grants.filter((x) => x.gone)) {
        toast.warning(t('The new invitation gives no access to {project}: it is no longer there.', { project: g.projectName || t('a project') }))
      }
    } catch (e) {
      toast.error(inviteRefusal(t, e, i.email))
      await load() // what it was refused for may be new here
    } finally {
      renewing.value = false
    }
  }

  return { open, failed, passOn, load, sent, withdraw, renew, renewing }
}
