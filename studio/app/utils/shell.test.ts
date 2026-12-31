// The shell's rules (US-R100-R106, US-R160-R163, US-R057), without a browser.
import { describe, expect, it } from 'vitest'
import {
  apiExample,
  errorCode,
  errorStatus,
  featureList,
  helpItems,
  installationUrl,
  isSection,
  matchShortcut,
  menuBarSections,
  newMenuItems,
  paletteActions,
  paletteGroupLabel,
  paletteGroups,
  palettePages,
  paletteProjects,
  paletteSections,
  reportProblemUrl,
  saveRefusal,
  sections,
  shortcuts,
  versionLine,
  type InstallationInfo,
  type PaletteItem,
} from './shell'
import type { WorkspaceOrg } from './workspace'
import { album, band, organisation } from '../../test/fake'

// Fake names from rockfaker (seed 42); ids, slugs and keys stay structural.
const DOC = album(0).title
const ORG = organisation(0).name
const ORG2 = organisation(1).name
const P1 = band(0).name
const P2 = band(1).name
const P3 = band(2).name

// The English text, with {params} filled in, as useT gives it with no Danish.
const t = (key: string, params?: Record<string, string | number>) =>
  key.replace(/\{(\w+)\}/g, (_, k: string) => String(params?.[k] ?? `{${k}}`))

const ids = <T extends { id: string }>(xs: T[]) => xs.map((x) => x.id)

describe('the sections (US-R100, US-R101)', () => {
  it('knows its sections and nothing else', () => {
    expect(isSection('media')).toBe(true)
    expect(isSection('settings')).toBe(true)
    expect(isSection('editor')).toBe(false)
    expect(isSection(undefined)).toBe(false)
    expect(isSection(['media'])).toBe(false)
  })

  it('puts the words in the middle and Activity and Project settings at the right', () => {
    const bar = menuBarSections(t, 'admin')
    expect(ids(bar.words)).toEqual(['media', 'global', 'components', 'lists', 'tags'])
    expect(ids(bar.tools)).toEqual(['activity', 'settings'])
  })

  it('has Getting started first until the person dismissed it, and Go to always has it (US-R100 AC-4, US-R306)', () => {
    expect(ids(menuBarSections(t, 'viewer', true).words)[0]).toBe('start')
    expect(ids(menuBarSections(t, 'viewer', false).words)).not.toContain('start')
    const ctx = { role: 'viewer' as const, projectOpen: true, canCreateOrg: false, canCreateProject: false }
    expect(paletteSections(t, ctx)[0]).toMatchObject({ key: 'goto:start', title: 'Getting started' })
  })

  it.each(['viewer', 'reviewer', 'editor', 'publisher', 'developer', 'admin'] as const)('has Project settings for a %s (US-R321)', (role) => {
    expect(ids(menuBarSections(t, role).tools)).toEqual(['activity', 'settings'])
  })

  it('shows no section for no role at all', () => {
    expect(menuBarSections(t, null)).toEqual({ words: [], tools: [] })
  })

  it('labels every section', () => {
    expect(sections(t).map((s) => s.label)).toEqual([
      'Getting started',
      'Media',
      'Global settings',
      'Components',
      'Lists',
      'Tags',
      'Activity',
      'Project settings',
    ])
  })
})

describe('New (US-R102)', () => {
  const ctx = (role: Parameters<typeof newMenuItems>[1]['role'], projectOpen = true, canCreateOrg = true, canCreateProject = true) => ({
    role,
    projectOpen,
    canCreateOrg,
    canCreateProject,
  })

  it('offers an admin everything, project items first', () => {
    expect(ids(newMenuItems(t, ctx('admin')))).toEqual(['document', 'upload', 'component', 'project', 'organisation'])
  })

  it('offers an editor no component', () => {
    expect(ids(newMenuItems(t, ctx('editor')))).toEqual(['document', 'upload', 'project', 'organisation'])
  })

  it('offers a viewer no project items', () => {
    expect(ids(newMenuItems(t, ctx('viewer')))).toEqual(['project', 'organisation'])
  })

  it('offers only a project and an organisation outside a project', () => {
    expect(ids(newMenuItems(t, ctx('admin', false)))).toEqual(['project', 'organisation'])
  })

  it('offers no organisation where none can be made (dev mode)', () => {
    expect(ids(newMenuItems(t, ctx(null, false, false)))).toEqual(['project'])
  })

  it('offers no project to someone who may not create one (US-R043)', () => {
    expect(ids(newMenuItems(t, ctx('admin', true, true, false)))).toEqual(['document', 'upload', 'component', 'organisation'])
  })

  it('groups the project items apart from the workspace items', () => {
    expect(newMenuItems(t, ctx('admin')).map((i) => i.group)).toEqual(['project', 'project', 'project', 'workspace', 'workspace'])
  })
})

describe('the palette (US-R103, US-R104)', () => {
  const orgs: WorkspaceOrg[] = [
    { id: 'o1', name: ORG, role: 'owner', canCreateProject: true, projects: [{ id: 'p1', name: P1, orgId: 'o1', role: 'admin' }, { id: 'p2', name: P2, orgId: 'o1', role: 'viewer' }] },
    { id: 'o2', name: ORG2, role: 'owner', canCreateProject: true, projects: [{ id: 'p3', name: P3, orgId: 'o2', role: 'editor' }] },
  ]

  it('lists every other project, with its organisation as detail', () => {
    expect(paletteProjects(orgs, 'p1').map((p) => [p.key, p.detail])).toEqual([
      ['project:p2', ORG],
      ['project:p3', ORG2],
    ])
  })

  it('lists the pages with slug and lamp', () => {
    const pages = palettePages(t, [
      { id: 'd1', type: 'page', slug: 'home', title: DOC, status: 'changed', updatedAt: '' },
      { id: 'd2', type: 'post', slug: 'news', title: '', status: 'draft', updatedAt: '', scheduledAt: 'x' },
    ])
    expect(pages.map((p) => [p.key, p.title, p.detail, p.lamp])).toEqual([
      ['page:page/d1', DOC, 'home', { state: 'changed', label: 'Changed' }],
      ['page:post/d2', 'news', 'news', { state: 'scheduled', label: 'Scheduled' }],
    ])
  })

  it('lists the sections only inside a project, as the role allows', () => {
    expect(paletteSections(t, { role: 'admin', projectOpen: false, canCreateOrg: true, canCreateProject: true })).toEqual([])
    expect(paletteSections(t, { role: null, projectOpen: true, canCreateOrg: true, canCreateProject: true }).map((s) => s.key)).not.toContain('goto:settings')
    expect(paletteSections(t, { role: 'viewer', projectOpen: true, canCreateOrg: true, canCreateProject: true }).map((s) => s.key)).toContain('goto:settings')
  })

  it('offers each action only where it can run', () => {
    const keys = (c: Parameters<typeof paletteActions>[1]) => paletteActions(t, c).map((a) => a.key)
    const inDoc = { role: 'publisher' as const, projectOpen: true, canCreateOrg: true, canCreateProject: true, documentOpen: true }
    expect(keys(inDoc)).toEqual([
      'action:new-document',
      'action:publish',
      'action:upload',
      'action:new-project',
      'action:new-organisation',
      'action:shortcuts',
      'action:log-out',
    ])
    expect(keys({ ...inDoc, role: 'editor' })).not.toContain('action:publish')
    expect(keys({ ...inDoc, documentOpen: false })).not.toContain('action:publish')
    expect(keys({ ...inDoc, role: 'viewer' })).toEqual(['action:new-project', 'action:new-organisation', 'action:shortcuts', 'action:log-out'])
    expect(keys({ ...inDoc, canCreateProject: false })).not.toContain('action:new-project')
    expect(keys({ ...inDoc, projectOpen: false, canCreateOrg: false })).toEqual(['action:new-project', 'action:shortcuts', 'action:log-out'])
  })

  const items: PaletteItem[] = [
    { key: 'action:a', group: 'actions', title: 'Log out', icon: 'x' },
    { key: 'project:p', group: 'projects', title: P1, detail: ORG, icon: 'x' },
    { key: 'page:x', group: 'pages', title: DOC, detail: 'home', icon: 'x' },
    { key: 'goto:media', group: 'goto', title: 'Media', icon: 'x' },
  ]

  it('groups the rows for GTCommandPalette: pages, go to, projects, actions', () => {
    const groups = paletteGroups(t, items)
    expect(groups.map((g) => g.label)).toEqual(['Pages', 'Go to', 'Projects', 'Actions'])
    expect(groups.map((g) => g.items.map((i) => i.id))).toEqual([['page:x'], ['goto:media'], ['project:p'], ['action:a']])
    expect(groups[2]!.items[0]).toEqual({ id: 'project:p', title: P1, detail: ORG, icon: 'x' })
  })

  it('keeps an empty group, which GTCommandPalette hides', () => {
    expect(paletteGroups(t, []).map((g) => g.items)).toEqual([[], [], [], []])
  })

  it('names the groups', () => {
    expect((['pages', 'goto', 'projects', 'actions'] as const).map((g) => paletteGroupLabel(t, g))).toEqual(['Pages', 'Go to', 'Projects', 'Actions'])
  })
})

describe('the shortcuts (US-R105, US-R106)', () => {
  const press = (key: string, mods: KeyboardEventInit = {}) => new KeyboardEvent('keydown', { key, ...mods })

  it.each([
    ['s', {}, 'save'],
    ['S', { shiftKey: true }, null],
    ['P', { shiftKey: true }, 'publish'],
    ['p', {}, null],
    ['z', {}, 'undo'],
    ['Z', { shiftKey: true }, 'redo'],
    ['k', {}, 'search'],
    ['K', { shiftKey: true }, null],
    ['k', { altKey: true }, null],
    ['x', {}, null],
  ] as const)('reads ⌘%s %o on a Mac as %s', (key, mods, want) => {
    expect(matchShortcut(press(key, { metaKey: true, ...mods }), true, false)).toBe(want)
  })

  it('reads Ctrl, not ⌘, off a Mac, and Ctrl+Y as redo there only', () => {
    expect(matchShortcut(press('k', { ctrlKey: true }), false, false)).toBe('search')
    expect(matchShortcut(press('k', { metaKey: true }), false, false)).toBe(null)
    expect(matchShortcut(press('k', { ctrlKey: true }), true, false)).toBe(null)
    expect(matchShortcut(press('y', { ctrlKey: true }), false, false)).toBe('redo')
    expect(matchShortcut(press('y', { metaKey: true }), true, false)).toBe(null)
  })

  it('takes ? as help only outside a text field, and Esc anywhere', () => {
    expect(matchShortcut(press('?'), true, false)).toBe('help')
    expect(matchShortcut(press('?', { shiftKey: true }), false, false)).toBe('help')
    expect(matchShortcut(press('?', { shiftKey: true }), false, true)).toBe(null)
    expect(matchShortcut(press('?'), true, true)).toBe(null)
    expect(matchShortcut(press('Escape'), true, true)).toBe('close')
    expect(matchShortcut(press('?', { ctrlKey: true }), true, false)).toBe(null)
    expect(matchShortcut(press('a'), true, false)).toBe(null)
  })

  it('keeps ⌘K working inside a text field', () => {
    expect(matchShortcut(press('k', { metaKey: true }), true, true)).toBe('search')
  })

  it('lists the seven shortcuts of the dialog', () => {
    expect(shortcuts(t).map((s) => s.id)).toEqual(['save', 'publish', 'undo', 'redo', 'search', 'close', 'help'])
  })

})

describe('Help (US-R160-R163)', () => {
  const info: InstallationInfo = {
    name: 'Resotone',
    version: '1.2.3',
    publicUrl: 'https://cms.example.com/',
    defaultLocale: 'da',
    supportAddress: 'support@example.com',
    binRetentionDays: 30,
    links: {
      documentation: 'https://example.com/docs',
      changelog: 'https://example.com/changes',
      reportProblem: 'https://github.com/acme/cms/issues/new',
    },
  }
  const project = { id: 'p1', name: P1, orgId: 'o1', role: 'admin' as const }

  it('lists every item when the installation has every address', () => {
    expect(ids(helpItems(t, info, project))).toEqual(['start', 'documentation', 'api', 'shortcuts', 'changelog', 'report', 'support'])
  })

  it('leaves out each link the installation has no address for, and the API reference outside a project', () => {
    const bare = { ...info, supportAddress: undefined, links: {} }
    expect(ids(helpItems(t, bare, null))).toEqual(['shortcuts'])
    expect(ids(helpItems(t, null, null))).toEqual(['shortcuts'])
  })

  it('names the project in the API reference and mails support', () => {
    const items = helpItems(t, info, project)
    expect(items.find((i) => i.id === 'api')?.label).toBe(`API reference for ${P1}`)
    expect(items.find((i) => i.id === 'support')?.href).toBe('mailto:support@example.com')
    expect(items.find((i) => i.id === 'shortcuts')?.hint).toBe('?')
  })

  it('fills in the version, and only the version, when reporting a problem', () => {
    const url = new URL(reportProblemUrl('https://github.com/acme/cms/issues/new', '1.2.3'))
    expect(url.searchParams.get('body')).toBe('Resotone version: 1.2.3\n\n')
    expect([...url.searchParams.keys()]).toEqual(['body'])
  })

  it('keeps a report address as it is without a version, with a body of its own, or unparsable', () => {
    expect(reportProblemUrl('https://x.test/new', undefined)).toBe('https://x.test/new')
    expect(reportProblemUrl('https://x.test/new?body=mine', '1')).toBe('https://x.test/new?body=mine')
    expect(reportProblemUrl('not a url', '1')).toBe('not a url')
  })

  it('shows the version, says when it could not be read, and is quiet while loading', () => {
    expect(versionLine(t, info, false)).toBe('Resotone v1.2.3 · self-hosted')
    expect(versionLine(t, null, true)).toBe('Version not available')
    expect(versionLine(t, null, false)).toBe('')
  })

  it('shows both versions when the server and Studio differ (US-R163 AC-3)', () => {
    expect(versionLine(t, info, false, '1.2.2')).toBe('Server v1.2.3, Studio v1.2.2 · self-hosted')
    expect(versionLine(t, info, false, '1.2.3')).toBe('Resotone v1.2.3 · self-hosted')
  })

  it.each(['', 'dev', '0.0.0'])('takes a build without a version ("%s") for no difference', (none) => {
    expect(versionLine(t, info, false, none)).toBe('Resotone v1.2.3 · self-hosted')
    expect(versionLine(t, { ...info, version: none || '0.0.0' }, false, '1.2.3')).toMatch(/^Resotone v/)
  })

  it('lists which optional parts are on, and nothing of how they are set up (US-R387 AC-6)', () => {
    const features = { email: true, singleSignOn: false, supportAddress: true }
    expect(featureList(t, { ...info, features })).toEqual([
      { label: 'Email', value: 'on' },
      { label: 'Single sign-on', value: 'off' },
      { label: 'Support address', value: 'on' },
    ])
    // An older server does not say.
    expect(featureList(t, info)).toEqual([])
    expect(featureList(t, null)).toEqual([])
  })

  it('writes the example call against the delivery API, never with a real key', () => {
    const url = installationUrl(info)
    const home = { id: 'd1', type: 'page', title: 'Home', slug: 'home' }
    expect(apiExample(url, { page: home, locale: 'en' })).toBe(
      ['curl "https://cms.example.com/delivery/v1/page/home?locale=en" \\', '  -H "Authorization: Bearer rk_pub_…"'].join('\n'),
    )
    // The page that was published first, in its folder (US-R161 AC-8).
    expect(apiExample(url, { page: { ...home, type: 'release', slug: 'tours/é b' }, locale: 'da' })).toContain('/release/tours/%C3%A9%20b?locale=da')
    // With nothing published it shows how a page is asked for.
    expect(apiExample(url, { page: null, locale: 'da' })).toContain('/page/home?locale=da')
  })
})

describe('a refused save (US-R057)', () => {
  it('says why for 403 and 404, and leaves every other failure alone', () => {
    expect(saveRefusal(t, 403)).toMatch(/no longer have edit access/)
    expect(saveRefusal(t, 404)).toMatch(/no longer exists/)
    expect(saveRefusal(t, 409)).toBeNull()
    expect(saveRefusal(t, 500)).toBeNull()
    expect(saveRefusal(t, undefined)).toBeNull()
  })

  it('reads the status wherever $fetch put it', () => {
    expect(errorStatus({ statusCode: 403 })).toBe(403)
    expect(errorStatus({ status: 404 })).toBe(404)
    expect(errorStatus({ response: { status: 409 } })).toBe(409)
    expect(errorStatus(new Error('x'))).toBeUndefined()
    expect(errorStatus(null)).toBeUndefined()
    expect(errorCode({ data: { code: 'already_invited' } })).toBe('already_invited')
    expect(errorCode(new Error('x'))).toBeUndefined()
    expect(errorCode(null)).toBeUndefined()
  })
})
