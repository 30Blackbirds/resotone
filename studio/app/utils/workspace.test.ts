// Where a person is (US-R023, US-R042), in one shape for both modes.
import { describe, expect, it } from 'vitest'
import type { Me } from '~/composables/useResonans'
import { atLeast, currentOrg, DEV_ORG_ID, findProject, initials, workspaceFromMe, workspaceFromSpaces } from './workspace'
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
  })

  it('lets an unknown or missing role do nothing', () => {
    expect(atLeast('owner', 'viewer')).toBe(false)
    expect(atLeast(null, 'viewer')).toBe(false)
    expect(atLeast(undefined, 'viewer')).toBe(false)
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

  it('lets only an owner or admin of an organisation create projects (US-R043)', () => {
    expect(workspaceFromMe(me).map((o) => o.canCreateProject)).toEqual([true, false])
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
      canCreateProject: true,
      projects: [{ id: 's1', name: 'Marketing', orgId: DEV_ORG_ID, role: 'admin' }],
    })
  })
})

describe('the open organisation', () => {
  const orgs = [
    { id: 'o1', name: 'A', canCreateProject: true, projects: [{ id: 'p1', name: 'P1', orgId: 'o1', role: 'admin' as const }] },
    { id: 'o2', name: 'B', canCreateProject: true, projects: [{ id: 'p2', name: 'P2', orgId: 'o2', role: 'admin' as const }] },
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
    ['30 Blackbirds', '3B'],
    ['', '?'],
    ['---', '?'],
  ])('writes %j as %j', (name, want) => {
    expect(initials(name)).toBe(want)
  })
})
