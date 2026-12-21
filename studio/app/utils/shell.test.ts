// The shell's rules (US-R100-R106, US-R160-R163, US-R057), without a browser.
import { describe, expect, it } from 'vitest'
import {
  apiExample,
  errorStatus,
  filterPalette,
  helpItems,
  isMac,
  isSection,
  isTypingTarget,
  keyLabel,
  matchShortcut,
  menuBarSections,
  moveSelection,
  newMenuItems,
  paletteActions,
  paletteGroupLabel,
  palettePages,
  paletteProjects,
  paletteSections,
  reportProblemUrl,
  saveRefusal,
  sections,
  shortcuts,
  versionLine,
  type InstallationInfo,
  type KeyPress,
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

  it.each(['viewer', 'editor', 'publisher', 'developer'] as const)('leaves Project settings out for a %s', (role) => {
    expect(ids(menuBarSections(t, role).tools)).toEqual(['activity'])
  })

  it('shows no section for no role at all', () => {
    expect(menuBarSections(t, null)).toEqual({ words: [], tools: [] })
  })

  it('labels every section', () => {
    expect(sections(t).map((s) => s.label)).toEqual([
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
  const ctx = (role: Parameters<typeof newMenuItems>[1]['role'], projectOpen = true, canCreateOrg = true) => ({
    role,
    projectOpen,
    canCreateOrg,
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

  it('groups the project items apart from the workspace items', () => {
    expect(newMenuItems(t, ctx('admin')).map((i) => i.group)).toEqual(['project', 'project', 'project', 'workspace', 'workspace'])
  })
})

describe('the palette (US-R103, US-R104)', () => {
  const orgs: WorkspaceOrg[] = [
    { id: 'o1', name: ORG, projects: [{ id: 'p1', name: P1, orgId: 'o1', role: 'admin' }, { id: 'p2', name: P2, orgId: 'o1', role: 'viewer' }] },
    { id: 'o2', name: ORG2, projects: [{ id: 'p3', name: P3, orgId: 'o2', role: 'editor' }] },
  ]

  it('lists every other project, with its organisation as detail', () => {
    expect(paletteProjects(orgs, 'p1').map((p) => [p.key, p.detail])).toEqual([
      ['project:p2', ORG],
      ['project:p3', ORG2],
    ])
  })

  it('lists the pages with slug and lamp', () => {
    const pages = palettePages([
      { id: 'd1', type: 'page', slug: 'home', title: DOC, status: 'published' },
      { id: 'd2', type: 'post', slug: 'news', title: '', status: 'draft' },
    ])
    expect(pages.map((p) => [p.key, p.title, p.detail, p.lamp])).toEqual([
      ['page:page/d1', DOC, 'home', 'published'],
      ['page:post/d2', 'news', 'news', 'draft'],
    ])
  })

  it('lists the sections only inside a project, as the role allows', () => {
    expect(paletteSections(t, { role: 'admin', projectOpen: false, canCreateOrg: true })).toEqual([])
    expect(paletteSections(t, { role: 'editor', projectOpen: true, canCreateOrg: true }).map((s) => s.key)).not.toContain('goto:settings')
    expect(paletteSections(t, { role: 'admin', projectOpen: true, canCreateOrg: true }).map((s) => s.key)).toContain('goto:settings')
  })

  it('offers each action only where it can run', () => {
    const keys = (c: Parameters<typeof paletteActions>[1]) => paletteActions(t, c).map((a) => a.key)
    const inDoc = { role: 'publisher' as const, projectOpen: true, canCreateOrg: true, documentOpen: true }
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
    expect(keys({ ...inDoc, projectOpen: false, canCreateOrg: false })).toEqual(['action:new-project', 'action:shortcuts', 'action:log-out'])
  })

  const items: PaletteItem[] = [
    { key: 'action:a', group: 'actions', title: 'Log out', icon: 'x' },
    { key: 'project:p', group: 'projects', title: P1, detail: ORG, icon: 'x' },
    { key: 'page:x', group: 'pages', title: DOC, detail: 'home', icon: 'x' },
    { key: 'goto:media', group: 'goto', title: 'Media', icon: 'x' },
  ]

  it('orders the groups pages, go to, projects, actions', () => {
    expect(filterPalette(items, '').map((i) => i.group)).toEqual(['pages', 'goto', 'projects', 'actions'])
  })

  it('filters by title and by detail, ignoring case', () => {
    expect(filterPalette(items, 'MEDIA').map((i) => i.key)).toEqual(['goto:media'])
    expect(filterPalette(items, ORG.slice(0, 5).toLowerCase()).map((i) => i.key)).toEqual(['project:p'])
    expect(filterPalette(items, '  home ').map((i) => i.key)).toEqual(['page:x'])
    expect(filterPalette(items, 'nothing like it')).toEqual([])
  })

  it('wraps the selection round at both ends', () => {
    expect(moveSelection(0, -1, 4)).toBe(3)
    expect(moveSelection(3, 1, 4)).toBe(0)
    expect(moveSelection(1, 1, 4)).toBe(2)
    expect(moveSelection(2, 1, 0)).toBe(0)
  })

  it('names the groups', () => {
    expect((['pages', 'goto', 'projects', 'actions'] as const).map((g) => paletteGroupLabel(t, g))).toEqual(['Pages', 'Go to', 'Projects', 'Actions'])
  })
})

describe('the shortcuts (US-R105, US-R106)', () => {
  const press = (key: string, mods: Partial<KeyPress> = {}): KeyPress => ({
    key,
    metaKey: false,
    ctrlKey: false,
    shiftKey: false,
    altKey: false,
    ...mods,
  })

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
    expect(matchShortcut(press('?'), true, true)).toBe(null)
    expect(matchShortcut(press('Escape'), true, true)).toBe('close')
    expect(matchShortcut(press('?', { ctrlKey: true }), true, false)).toBe(null)
    expect(matchShortcut(press('a'), true, false)).toBe(null)
  })

  it('keeps ⌘K working inside a text field', () => {
    expect(matchShortcut(press('k', { metaKey: true }), true, true)).toBe('search')
  })

  it('writes the keys as the platform does', () => {
    expect(isMac('MacIntel')).toBe(true)
    expect(isMac('Win32')).toBe(false)
    expect([keyLabel('mod', true), keyLabel('shift', true), keyLabel('mod', false), keyLabel('shift', false), keyLabel('K', true)]).toEqual([
      '⌘',
      '⇧',
      'Ctrl',
      'Shift',
      'K',
    ])
  })

  it('lists the seven shortcuts of the dialog', () => {
    expect(shortcuts(t).map((s) => s.id)).toEqual(['save', 'publish', 'undo', 'redo', 'search', 'close', 'help'])
  })

  it('knows a text field from a button', () => {
    const el = (html: string) => {
      const d = document.createElement('div')
      d.innerHTML = html
      return d.firstElementChild
    }
    expect(isTypingTarget(el('<input>'))).toBe(true)
    expect(isTypingTarget(el('<input type="search">'))).toBe(true)
    expect(isTypingTarget(el('<input type="checkbox">'))).toBe(false)
    expect(isTypingTarget(el('<textarea></textarea>'))).toBe(true)
    expect(isTypingTarget(el('<select></select>'))).toBe(true)
    expect(isTypingTarget(el('<button></button>'))).toBe(false)
    expect(isTypingTarget(null)).toBe(false)
    const editable = el('<div></div>') as HTMLElement
    Object.defineProperty(editable, 'isContentEditable', { value: true })
    expect(isTypingTarget(editable)).toBe(true)
  })
})

describe('Help (US-R160-R163)', () => {
  const info: InstallationInfo = {
    name: 'Resotone',
    version: '1.2.3',
    publicUrl: 'https://cms.example.com/',
    defaultLocale: 'da',
    supportAddress: 'support@example.com',
    links: {
      documentation: 'https://example.com/docs',
      changelog: 'https://example.com/changes',
      reportProblem: 'https://github.com/acme/cms/issues/new',
    },
  }
  const project = { id: 'p1', name: P1, orgId: 'o1', role: 'admin' as const }

  it('lists every item when the installation has every address', () => {
    expect(ids(helpItems(t, info, project))).toEqual(['documentation', 'api', 'shortcuts', 'changelog', 'report', 'support'])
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

  it('writes the example call against the delivery API, never with a real token', () => {
    expect(apiExample(info, 'p1')).toBe(
      [
        'curl "https://cms.example.com/delivery/v1/page/home?locale=da" \\',
        '  -H "Authorization: Bearer <delivery token>" \\',
        '  -H "X-Scope-OrgID: p1"',
      ].join('\n'),
    )
    expect(apiExample({ publicUrl: 'https://x.test', defaultLocale: '' }, 'p', 'a b')).toContain('/page/a%20b?locale=en')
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
  })
})
