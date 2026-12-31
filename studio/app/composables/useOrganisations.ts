// The API's management of organisations, projects and their members (US-R025,
// R026, R028, R031, R032, R045, R047-R050). A change of what the person was
// shown carries the version it had, so a stale one is refused.
import type { OrgMemberList, ProjectCopying } from '~/composables/useResonans'
import type { ActivityPage, ActivityQuery } from '~/utils/activity/entries'
import type { ProjectSummary } from '~/utils/projects'

export interface OrganisationDetail {
  id: string
  name: string
  slug: string
  role: string
  version: number
}

/** What a project holds, shown before it is deleted. */
export interface ProjectCounts {
  documents: number
  assets: number
  members: number
  apiKeys: number
  webhooks: number
}

export interface ProjectDetail {
  id: string
  orgId: string
  name: string
  slug: string
  version: number
  counts?: ProjectCounts
  copying?: ProjectCopying
}

export interface ProjectMember {
  personId: string
  displayName: string
  email?: string
  role: string
  status: string
  /** Where the role comes from: the project, or the person's organisation role. */
  via: 'direct' | 'organisation'
  orgRole: string
}

/** Somebody to ask for access: a name and an organisation role, never an email. */
export interface Contact {
  personId: string
  displayName: string
  role: string
}

/** What a move does; person ids, named in `people`. */
export interface ProjectMove {
  slug: string
  slugTaken?: boolean
  gains: string[]
  loses: string[]
  missing: string[]
  people: { personId: string; displayName: string; disabled?: boolean }[]
}

export interface MoveInput {
  orgId: string
  addMissingMembers?: boolean
  slug?: string
}

export interface DuplicateInput {
  name: string
  slug: string
  /** Copy the pages and the media too. */
  content: boolean
}

/** The last copy the person made of a project. */
export interface ProjectDuplicate extends DuplicateInput {
  id: string
  state: 'queued' | 'running' | 'done' | 'failed'
  percent: number
  projectId: string
  createdAt: string
  finishedAt?: string
  /** Media files the storage did not have. */
  missingFiles?: number
  errorCode?: string
}

export interface ProjectDuplicates {
  /** False where the storage cannot read its files back. */
  contentAvailable: boolean
  /** One is being made of the project, this person's or another Admin's. */
  running: boolean
  duplicate: ProjectDuplicate | null
}

const org = (id: string, rest = '') => `/api/v1/organisations/${encodeURIComponent(id)}${rest}`
const project = (id: string, rest = '') => `/api/v1/projects/${encodeURIComponent(id)}${rest}`
const person = (id: string) => `/members/${encodeURIComponent(id)}`
const at = (version: number) => ({ 'If-Match': `"${version}"` })
const confirmed = (slug: string) => `?confirm=${encodeURIComponent(slug)}`

export function useOrganisations() {
  const { request } = useResonans()
  return {
    organisation: (id: string) => request<OrganisationDetail>(org(id)),
    updateOrganisation: (o: OrganisationDetail, change: { name?: string; slug?: string }) =>
      request<OrganisationDetail>(org(o.id), { method: 'PATCH', body: change, headers: at(o.version) }),
    /** `typed` is the address the person typed; the server compares it. */
    deleteOrganisation: (o: OrganisationDetail, typed: string) =>
      request<unknown>(org(o.id, confirmed(typed)), { method: 'DELETE', headers: at(o.version) }),
    contacts: (orgId: string) => request<{ contacts: Contact[] }>(org(orgId, '/contacts')).then((r) => r.contacts),
    members: (orgId: string) => request<OrgMemberList>(org(orgId, '/members')),
    /** Its days are those of `timeZone`: an organisation has none of its own. */
    activity: (orgId: string, query: ActivityQuery & { timeZone: string }) => request<ActivityPage>(org(orgId, '/activity'), { query }),
    removeMember: (orgId: string, personId: string) => request<unknown>(org(orgId, person(personId)), { method: 'DELETE' }),
    setMemberDisabled: (orgId: string, personId: string, disabled: boolean) =>
      request<unknown>(org(orgId, `${person(personId)}/${disabled ? 'disable' : 'enable'}`), { method: 'POST' }),

    /** What the cards of an organisation's projects say, by project id. */
    summaries: (orgId: string) =>
      request<{ projects: { id: string; summary?: ProjectSummary }[] }>(org(orgId, '/projects?summary=1')).then(
        (r) => new Map(r.projects.flatMap((p) => (p.summary ? [[p.id, p.summary] as const] : []))),
      ),
    project: (id: string) => request<ProjectDetail>(project(id, '?counts=1')),
    renameProject: (p: Pick<ProjectDetail, 'id' | 'version'>, name: string) =>
      request<ProjectDetail>(project(p.id), { method: 'PATCH', body: { name }, headers: at(p.version) }),
    deleteProject: (p: ProjectDetail, typed: string) =>
      request<unknown>(project(p.id, confirmed(typed)), { method: 'DELETE', headers: at(p.version) }),
    /** What a move would do; it changes nothing. */
    previewMove: (id: string, orgId: string) =>
      request<ProjectMove>(project(id, '/move?dryRun=true'), { method: 'POST', body: { orgId } }),
    moveProject: (p: ProjectDetail, input: MoveInput) =>
      request<ProjectMove>(project(p.id, '/move'), { method: 'POST', body: input, headers: at(p.version) }),
    duplicates: (id: string) => request<ProjectDuplicates>(project(id, '/duplicates')),
    /** Starts a copy, and answers with the new project. */
    duplicateProject: (id: string, input: DuplicateInput) =>
      request<ProjectDetail>(project(id, '/duplicates'), { method: 'POST', body: input }),
    /** With `everyone` also the organisation's members without access to it,
     *  with the role "none" and by name only. */
    projectMembers: (id: string, { everyone = false } = {}) =>
      request<{ members: ProjectMember[] }>(project(id, `/members${everyone ? '?everyone=1' : ''}`)).then((r) => r.members),
    setProjectRole: (id: string, personId: string, role: string) =>
      request<ProjectMember>(project(id, person(personId)), { method: 'PUT', body: { role } }),
    removeProjectMember: (id: string, personId: string) => request<unknown>(project(id, person(personId)), { method: 'DELETE' }),
    leaveProject: (id: string) => request<unknown>(project(id, '/members/me'), { method: 'DELETE' }),
  }
}
