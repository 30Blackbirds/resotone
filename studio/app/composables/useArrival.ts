// Where a person lands once an invitation let them in: in the project it gave,
// else at the organisation's projects (US-R008). The same for a link, for the
// pending list and for a first sign-in that accepted what was waiting.
import { useToast } from '@grundtone/vue'
import type { ProjectGrant } from '~/composables/useResonans'
import { findProject } from '~/utils/workspace'

/** What one accepted invitation gave. */
export interface Joined {
  orgId: string
  granted: ProjectGrant[]
  skipped?: ProjectGrant[]
}

export function useArrival() {
  const { t } = useT()
  const ws = useWorkspace()
  const toast = useToast()

  /** Goes to what the invitations gave, as `me` has it now. */
  async function land(joined: Joined[]) {
    const granted = joined.flatMap((j) => j.granted)
    // Of very many projects the server lists only some: then a missing one
    // says nothing.
    const missing = ws.me.value?.truncated ? [] : granted.filter((g) => !findProject(ws.orgs.value, g.projectId))
    const lost = [...joined.flatMap((j) => j.skipped ?? []), ...missing]
    for (const { orgId } of joined) {
      const org = ws.orgs.value.find((o) => o.id === orgId)
      if (org) toast.success(t('Welcome to {org}.', { org: org.name }))
    }
    for (const g of lost) {
      toast.warning(t('You did not get access to {project}: it is no longer there.', { project: g.projectName || t('a project') }))
    }
    const project = granted.map((g) => findProject(ws.orgs.value, g.projectId)).find((p) => p !== null)
    if (project) await ws.openProject(project)
    else await ws.openOrg(joined[0]!.orgId)
  }

  /** The person has just accepted invitations: goes to what they gave. */
  async function arrive(joined: Joined[]) {
    await ws.loadMe()
    if (ws.meError.value) await navigateTo('/')
    else await land(joined)
  }

  /** Reads who the person is as they enter Studio. A first sign-in accepts
   *  the invitations that waited for it (US-R037), and goes to what they gave. */
  async function enter() {
    await ws.loadMe()
    const joined = ws.me.value?.accepted
    if (joined?.length) await land(joined)
  }

  return { arrive, enter }
}
