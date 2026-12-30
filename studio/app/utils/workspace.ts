// The organisations and projects a person can open, in one shape for both of
// Studio's modes: signed in, they come from GET /api/v1/me (US-R013); in dev
// mode, the local spaces are one development organisation. The shell's
// switchers, overview and palette read only this shape.
import type { Me, ProjectCopying } from '~/composables/useResonans'
import type { Translate } from '~/utils/shell'

/** A project role, lowest first (platform-standards §5). */
export const PROJECT_ROLES = ['viewer', 'reviewer', 'editor', 'publisher', 'developer', 'admin'] as const
export type ProjectRole = (typeof PROJECT_ROLES)[number]

/** The project roles Studio offers when it gives someone access. */
export const GIVEN_ROLES = ['viewer', 'reviewer', 'editor', 'publisher', 'admin'] as const satisfies readonly ProjectRole[]

/** An organisation role, lowest first (US-R027). */
export const ORG_ROLES = ['member', 'admin', 'owner'] as const
export type OrgRole = (typeof ORG_ROLES)[number]


export function projectRoleLabel(t: Translate, role: string): string {
  const labels: Record<string, string> = {
    viewer: t('Viewer'),
    reviewer: t('Reviewer'),
    editor: t('Editor'),
    publisher: t('Publisher'),
    developer: t('Developer'),
    admin: t('Admin'),
  }
  return labels[role] ?? role
}

/** What a role can do, in one line, for whoever gives it. */
export function projectRoleNote(t: Translate, role: ProjectRole): string {
  return {
    viewer: t('Reads and comments'),
    reviewer: t('Reads, comments, and approves pages or sends them back'),
    editor: t('Writes pages and sends them for review'),
    publisher: t('Also publishes and approves'),
    developer: t('Also changes components and settings'),
    admin: t('Also runs the project'),
  }[role]
}

export function orgRoleLabel(t: Translate, role: string): string {
  return role === 'owner' ? t('Owner') : role === 'admin' ? t('Admin') : t('Member')
}

/** What a person whose membership is disabled is told (US-R032). */
export function disabledNote(t: (key: string, params?: Record<string, string>) => string, org: string): string {
  return t('Your account is disabled in {org}. Ask one of its owners or admins to enable it. Your other organisations are not affected.', { org })
}

/** Whether `role` may do what needs `min`. An unknown role may do nothing. */
export function atLeast(role: string | null | undefined, min: ProjectRole): boolean {
  const have = PROJECT_ROLES.indexOf(role as ProjectRole)
  return have >= 0 && have >= PROJECT_ROLES.indexOf(min)
}

/** Whether `role` may approve a page or send it back. No part of the order: an
 *  Editor ranks above a Reviewer and may not. */
export function mayReview(role: string | null | undefined): boolean {
  return role === 'reviewer' || atLeast(role, 'publisher')
}

export interface WorkspaceProject {
  id: string
  name: string
  orgId: string
  role: ProjectRole | null
  /** Where the role comes from: given in the project, or through a role in the
   *  organisation (US-R050). Not known in dev mode. */
  via?: 'direct' | 'organisation'
  /** The role asks for a second sign-in step this sign-in did not use: the API
   *  refuses everything in it until then (US-R015). */
  needsSecondStep?: boolean
  /** It is a copy that is not ready: the API refuses everything in it. */
  copying?: ProjectCopying
}

export interface WorkspaceOrg {
  id: string
  name: string
  /** The person's own role in it. */
  role: OrgRole
  /** Whether the person may create projects in it: an owner or admin of it
   *  (US-R043). */
  canCreateProject: boolean
  /** The person's membership is disabled: they can do nothing here (US-R032). */
  disabled?: boolean
  /** As for a project, for the person's role in the organisation. */
  needsSecondStep?: boolean
  projects: WorkspaceProject[]
}

/** The id of dev mode's one organisation. */
export const DEV_ORG_ID = 'development'

/** Every organisation in `me`, each with the projects the person can open. */
export function workspaceFromMe(me: Me | null | undefined): WorkspaceOrg[] {
  return (me?.orgs ?? []).map((o) => ({
    id: o.id,
    name: o.name,
    role: o.role === 'owner' || o.role === 'admin' ? o.role : 'member',
    canCreateProject: o.status !== 'disabled' && (o.role === 'owner' || o.role === 'admin'),
    disabled: o.status === 'disabled',
    needsSecondStep: o.needsSecondStep === true,
    projects: o.projects.map((p) => ({
      id: p.id,
      name: p.name,
      orgId: o.id,
      role: PROJECT_ROLES.includes(p.role as ProjectRole) ? (p.role as ProjectRole) : null,
      via: p.via,
      needsSecondStep: p.needsSecondStep === true,
      ...(p.copying && { copying: p.copying }),
    })),
  }))
}

/** Dev mode: every local space is a project of one organisation, and the
 *  developer may do everything in it. */
export function workspaceFromSpaces(spaces: { id: string; name: string }[], orgName: string): WorkspaceOrg[] {
  return [
    {
      id: DEV_ORG_ID,
      name: orgName,
      role: 'owner',
      canCreateProject: true,
      projects: spaces.map((s) => ({ id: s.id, name: s.name, orgId: DEV_ORG_ID, role: 'admin' as const })),
    },
  ]
}

/** The project with `id`, in whichever organisation holds it. */
export function findProject(orgs: WorkspaceOrg[], id: string | null | undefined): WorkspaceProject | null {
  if (!id) return null
  for (const o of orgs) {
    const p = o.projects.find((x) => x.id === id)
    if (p) return p
  }
  return null
}

/** The organisation to show: the open project's, else the remembered one if
 *  the person is still in it, else the first. */
export function currentOrg(orgs: WorkspaceOrg[], projectId: string | null, rememberedOrgId: string | null): WorkspaceOrg | null {
  const p = findProject(orgs, projectId)
  return (
    orgs.find((o) => o.id === p?.orgId) ?? orgs.find((o) => o.id === rememberedOrgId) ?? orgs[0] ?? null
  )
}

/** Up to two letters for an organisation's badge: the first letters of its
 *  first two words, or the first two letters of one word. */
export function initials(name: string): string {
  const words = name.replace(/[^\p{L}\p{N} ]/gu, ' ').trim().split(/\s+/).filter(Boolean)
  const letters = words.length > 1 ? words[0]![0]! + words[1]![0]! : (words[0] ?? '').slice(0, 2)
  return letters.toUpperCase() || '?'
}
