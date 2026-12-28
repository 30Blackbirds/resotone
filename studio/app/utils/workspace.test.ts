// Where a person is (US-R023, US-R042), in one shape for both modes.
import { describe, expect, it } from 'vitest'
import type { Me } from '~/composables/useResonans'
import { PROJECT_ROLES, atLeast, mayReview, currentOrg, DEV_ORG_ID, findProject, initials, orgRoleLabel, projectRoleLabel, workspaceFromMe, workspaceFromSpaces } from './workspace'
import { t } from '~/test/nuxt'
import { band, organisation, person } from '../../test/fake'

// Fake names from rockfaker (seed 42); ids and roles stay structural.
const ORG = organisation(0).name
const ORG2 = organisation(1).name
const P1 = band(0).name
const P2 = band(1).name

describe('roles', () => {
  it('orders viewer, editor, publisher, developer, admin', () => {
    expect(atLeast('admin', 'viewer')).toBe(true)
    expect(atLeast('editor', 'editor')).toBe(true)
    expect(atLeast('editor', 'publisher')).toBe(false)
    expect(atLeast('developer', 'publisher')).toBe(true)
    expect(atLeast('reviewer', 'viewer')).toBe(true)
    expect(atLeast('reviewer', 'editor')).toBe(false)
  })

  it('lets an unknown or missing role do nothing', () => {
    expect(atLeast('owner', 'viewer')).toBe(false)
    expect(atLeast(null, 'viewer')).toBe(false)
    expect(atLeast(undefined, 'viewer')).toBe(false)
  })
})

describe('role names', () => {
  it('names the three organisation roles (US-R027)', () => {
    expect(['owner', 'admin', 'member'].map((r) => orgRoleLabel(t, r))).toEqual(['Owner', 'Admin', 'Member'])
  })

  it('names the project roles, and shows one it does not know as it is', () => {
    expect(['viewer', 'editor', 'publisher', 'developer', 'admin', 'guest'].map((r) => projectRoleLabel(t, r))).toEqual([
      'Viewer', 'Editor', 'Publisher', 'Developer', 'Admin', 'guest',
    ])
  })
})

describe('signed in', () => {
  const me = {
    orgs: [
      { id: 'o1', name: ORG, role: 'admin', projects: [{ id: 'p1', name: P1, role: 'editor' }, { id: 'p2', name: P2, role: 'superuser' }] },
      { id: 'o2', name: ORG2, role: 'member', projects: [] },
    ],
  } as unknown as Me

  it('reads every organisation and its projects, with each role', () => {
    const orgs = workspaceFromMe(me)
    expect(orgs.map((o) => [o.id, o.projects.map((p) => [p.id, p.orgId, p.role])])).toEqual([
      ['o1', [['p1', 'o1', 'editor'], ['p2', 'o1', null]]],
      ['o2', []],
    ])
  })

  it('says where a second sign-in step is asked for, and only there (US-R015)', () => {
    const [first, second] = me.orgs
    const asked = { orgs: [{ ...first, needsSecondStep: true, projects: [first!.projects[0], { ...first!.projects[1], needsSecondStep: true }] }, second] } as unknown as Me
    const orgs = workspaceFromMe(asked)
    expect(orgs.map((o) => o.needsSecondStep)).toEqual([true, false])
    expect(orgs[0]!.projects.map((p) => p.needsSecondStep)).toEqual([false, true])
  })

  it('lets only an owner or admin of an organisation create projects (US-R043)', () => {
    expect(workspaceFromMe(me).map((o) => o.canCreateProject)).toEqual([true, false])
    expect(workspaceFromMe(me).map((o) => o.role)).toEqual(['admin', 'member'])
  })

  it('says where a role comes from, and lets a disabled admin create nothing (US-R050, US-R032)', () => {
    const [org] = workspaceFromMe({ orgs: [{ id: 'o1', name: ORG, role: 'admin', status: 'disabled', projects: [{ id: 'p1', name: P1, role: 'admin', via: 'organisation' }] }] } as unknown as Me)
    expect([org!.disabled, org!.canCreateProject, org!.projects[0]!.via]).toEqual([true, false, 'organisation'])
  })

  it('has nothing before /me has answered', () => {
    expect(workspaceFromMe(null)).toEqual([])
    expect(workspaceFromMe({} as Me)).toEqual([])
  })
})

describe('dev mode', () => {
  it('makes the local spaces the projects of one organisation, all of them admin', () => {
    const [org, ...rest] = workspaceFromSpaces([{ id: 's1', name: 'Marketing' }], 'Development')
    expect(rest).toEqual([])
    expect(org).toEqual({
      id: DEV_ORG_ID,
      name: 'Development',
      role: 'owner',
      canCreateProject: true,
      projects: [{ id: 's1', name: 'Marketing', orgId: DEV_ORG_ID, role: 'admin' }],
    })
  })
})

describe('the open organisation', () => {
  const orgs = [
    { id: 'o1', name: 'A', role: 'owner' as const, canCreateProject: true, projects: [{ id: 'p1', name: 'P1', orgId: 'o1', role: 'admin' as const }] },
    { id: 'o2', name: 'B', role: 'owner' as const, canCreateProject: true, projects: [{ id: 'p2', name: 'P2', orgId: 'o2', role: 'admin' as const }] },
  ]

  it('finds a project in any organisation', () => {
    expect(findProject(orgs, 'p2')?.name).toBe('P2')
    expect(findProject(orgs, 'nope')).toBeNull()
    expect(findProject(orgs, null)).toBeNull()
  })

  it("is the open project's, then the remembered one, then the first", () => {
    expect(currentOrg(orgs, 'p2', 'o1')?.id).toBe('o2')
    expect(currentOrg(orgs, null, 'o2')?.id).toBe('o2')
    expect(currentOrg(orgs, null, 'gone')?.id).toBe('o1')
    expect(currentOrg([], null, null)).toBeNull()
  })
})

describe('initials', () => {
  it.each([
    // One word gives its first two letters, two words their first letters.
    [organisation(0).slug, 'MU'],
    [person(0).name, 'SG'],
    ['  \u00e5se  \u00f8ster ', '\u00c5\u00d8'],
    [`3 ${band(0).name}`, '3K'],
    ['', '?'],
    ['---', '?'],
  ])('writes %j as %j', (name, want) => {
    expect(initials(name)).toBe(want)
  })
})

it('lets everyone but a Viewer and an Editor approve pages (US-R165 AC-1)', () => {
  expect(PROJECT_ROLES.filter(mayReview)).toEqual(['reviewer', 'publisher', 'developer', 'admin'])
  expect([null, undefined, '', 'owner'].some(mayReview)).toBe(false)
})
