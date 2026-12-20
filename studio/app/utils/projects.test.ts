import { describe, expect, it } from 'vitest'
import type { Me, MeOrganisation } from '~/composables/useResonans'
import { isGroup, pickedProject, projectChoices, projectOptions, projectRole, roleAtLeast } from './projects'

const org = (name: string, ...projects: string[]): MeOrganisation => ({
  id: `o-${name}`,
  name,
  slug: name.toLowerCase(),
  role: 'member',
  status: 'active',
  projects: projects.map((p) => ({ id: `p-${p}`, name: p, slug: p.toLowerCase(), role: 'editor', via: 'direct' })),
})
const me = (...orgs: MeOrganisation[]): Me => ({ person: { id: 'x', displayName: 'X' }, orgs, invitations: [] })

describe('projectChoices', () => {
  it('lists every project across organisations, in order', () => {
    expect(projectChoices(me(org('A', 'One', 'Two'), org('B', 'Three')))).toEqual([
      { id: 'p-One', name: 'One' },
      { id: 'p-Two', name: 'Two' },
      { id: 'p-Three', name: 'Three' },
    ])
  })
  it('is empty without a person', () => {
    expect(projectChoices(null)).toEqual([])
    expect(projectChoices(undefined)).toEqual([])
  })
})

describe('projectOptions', () => {
  it('starts with the token project and groups the rest by organisation', () => {
    expect(projectOptions(me(org('A', 'One'), org('B', 'Two', 'Three')), 'Default')).toEqual([
      { value: '', label: 'Default' },
      { label: 'A', options: [{ value: 'p-One', label: 'One' }] },
      {
        label: 'B',
        options: [
          { value: 'p-Two', label: 'Two' },
          { value: 'p-Three', label: 'Three' },
        ],
      },
    ])
  })
  it('leaves out an organisation the person reaches no project in', () => {
    expect(projectOptions(me(org('Empty'), org('A', 'One')), 'Default').map((o) => o.label)).toEqual(['Default', 'A'])
  })
  it('offers only the token project without a person', () => {
    expect(projectOptions(null, 'Default')).toEqual([{ value: '', label: 'Default' }])
  })
})

describe('pickedProject', () => {
  const m = me(org('A', 'One'))
  it('finds the picked project', () => {
    expect(pickedProject(m, 'p-One')).toEqual({ id: 'p-One', name: 'One' })
  })
  it('is null for the token project and for a value that is not offered', () => {
    expect(pickedProject(m, '')).toBeNull()
    expect(pickedProject(m, 'p-elsewhere')).toBeNull()
  })
})

describe('isGroup', () => {
  it('tells an organisation group from the default option', () => {
    const [first, ...groups] = projectOptions(me(org('A', 'One')), 'Default')
    expect(first && isGroup(first)).toBe(false)
    expect(groups.every(isGroup)).toBe(true)
  })
})

describe('projectRole and roleAtLeast', () => {
  const me = {
    person: { id: 'p', displayName: 'P' },
    invitations: [],
    orgs: [{ id: 'o', name: 'O', slug: 'o', role: 'member', status: 'active', projects: [{ id: 'a', name: 'A', slug: 'a', role: 'editor', via: 'direct' as const }] }],
  }
  it('finds the role in a project and orders roles as the server does', () => {
    expect(projectRole(me, 'a')).toBe('editor')
    expect(projectRole(me, 'b')).toBe('')
    expect(projectRole(null, 'a')).toBe('')
    expect(roleAtLeast('editor', 'viewer')).toBe(true)
    expect(roleAtLeast('editor', 'publisher')).toBe(false)
    expect(roleAtLeast('admin', 'publisher')).toBe(true)
    expect(roleAtLeast('', 'viewer')).toBe(false)
  })
})
