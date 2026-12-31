// The menu bar (US-R100, US-R102, US-R160-R163, US-R023, US-R042): what it
// shows outside and inside a project, for each role and each mode.
import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, reactive, ref } from 'vue'
import { navigateTo, plugins, resetNuxt, route, stubNuxt, stubShell, track } from '~/test/nuxt'
import type { WorkspaceOrg, WorkspaceProject } from '~/utils/workspace'
import { band, organisation, person } from '../../../test/fake'

// Fake names from rockfaker (seed 42); ids, slugs and keys stay structural.
const ME = person(0).name
const ORG = organisation(0).name
const ORG2 = organisation(1).name
const P1 = band(0).name
const P2 = band(1).name

stubNuxt()

const auth = {
  enabled: ref(true),
  user: ref<{ sub: string; name?: string } | null>({ sub: 'u1', name: ME }),
  canSwitch: ref(false),
  switchProject: vi.fn(),
  signOut: vi.fn(async () => false),
}
vi.stubGlobal('useAuth', () => auth)
vi.stubGlobal('userLabel', (u: { name?: string; sub?: string } | null) => u?.name || u?.sub || '')

const orgs = ref<WorkspaceOrg[]>([
  {
    id: 'o1',
    name: ORG,
    role: 'owner',
    canCreateProject: true,
    projects: [
      { id: 'p1', name: P1, orgId: 'o1', role: 'admin' },
      { id: 'p2', name: P2, orgId: 'o1', role: 'viewer' },
    ],
  },
  { id: 'o2', name: ORG2, role: 'member', canCreateProject: false, projects: [] },
])
const ORGS = orgs.value
const me = ref<{ invitations: unknown[]; person?: { language?: string } } | null>(null)
const project = ref<WorkspaceProject | null>(null)
const ws = reactive({
  orgs,
  org: ref<WorkspaceOrg | null>(null),
  project,
  role: ref<string | null>(null),
  projectOpen: ref(false),
  canCreateOrg: ref(true),
  canCreateProject: ref(true),
  switchOrg: vi.fn(),
  openProject: vi.fn(),
  allProjects: vi.fn(),
})
function open(p: WorkspaceProject | null) {
  project.value = p
  ws.org = p ? orgs.value.find((o) => o.id === p.orgId)! : orgs.value[0]!
  ws.role = p?.role ?? null
  ws.projectOpen = p !== null
}
// useWorkspace returns refs; reactive() above unwraps them, so hand out refs.
vi.stubGlobal('useWorkspace', () => ({
  orgs,
  org: { get value() { return ws.org } },
  project,
  role: { get value() { return ws.role } },
  me,
  projectOpen: { get value() { return ws.projectOpen } },
  canCreateOrg: { get value() { return ws.canCreateOrg } },
  canCreateProject: { get value() { return ws.canCreateProject } },
  switchOrg: ws.switchOrg,
  openProject: ws.openProject,
  allProjects: ws.allProjects,
}))

const installation = {
  info: ref<Record<string, unknown> | null>({
    name: 'Resotone',
    version: '0.14.2',
    publicUrl: 'https://cms.example.com',
    defaultLocale: 'en',
    supportAddress: 'support@example.com',
    links: { documentation: 'https://docs.example.com', reportProblem: 'https://github.com/a/b/issues/new' },
  }),
  failed: ref(false),
  studio: ref(''),
  load: vi.fn(async () => {}),
}
const INFO = installation.info.value
vi.stubGlobal('useInstallation', () => installation)
const guide = { state: ref<{ dismissed: boolean } | null>(null), load: vi.fn(async () => {}) }
vi.stubGlobal('useGettingStarted', () => guide)

const { useShell } = await stubShell()
const MenuBar = (await import('./MenuBar.vue')).default
const MenuButton = (await import('./MenuButton.vue')).default

function make() {
  return mount(MenuBar, {
    global: {
      plugins: [plugins],
      components: { ShellMenuButton: MenuButton },
      stubs: { NuxtLink: { props: ['to'], template: '<a :href="to" v-bind="$attrs"><slot /></a>' } },
    },
    attachTo: document.body,
  })
}
const texts = (w: ReturnType<typeof make>) => w.findAll('.rz-mi').map((b) => b.text())
async function openMenu(w: ReturnType<typeof make>, label: string) {
  const b = w.findAll('button[aria-haspopup="menu"]').find((x) => x.text().includes(label))
  if (!b) throw new Error(`no menu button ${label}`)
  await b.trigger('click')
  return w.findAll('[role="menu"] [role^="menuitem"]').map((i) => i.text().replace(/^✓/, ''))
}

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  auth.enabled.value = true
  auth.canSwitch.value = false
  me.value = null
  orgs.value = ORGS
  auth.signOut.mockReset().mockResolvedValue(false)
  ws.canCreateOrg = true
  ws.canCreateProject = true
  installation.info.value = INFO
  installation.failed.value = false
  installation.studio.value = ''
  guide.state.value = null
  guide.load.mockClear()
  ws.switchOrg.mockClear()
  ws.openProject.mockClear()
  ws.allProjects.mockClear()
  open(null)
})

describe('outside a project', () => {
  it('names the organisation and its two pages, and no project tools', () => {
    const w = make()
    expect(w.text()).toContain(ORG)
    expect(texts(w)).toEqual(expect.arrayContaining(['Projects', 'Members']))
    expect(w.find('[aria-label="Activity"]').exists()).toBe(false)
    expect(w.text()).not.toContain('Media')
    w.unmount()
  })

  it('shows how many invitations wait for the person, and opens them (US-R037)', async () => {
    const w = make()
    const button = () => w.findAll('button').find((b) => b.text().startsWith('Invitations'))
    expect(button()).toBeUndefined()
    me.value = { invitations: [{}, {}] }
    await w.vm.$nextTick()
    expect(button()!.text()).toBe('Invitations2')
    await button()!.trigger('click')
    expect(useShell().dialog.value).toBe('invitations')
    w.unmount()
  })

  it('marks the page that is open', () => {
    route.path = '/organization'
    const w = make()
    expect(w.get('a.on').text()).toBe('Members')
    w.unmount()
  })

  it('switches organisation from its menu, with project counts and a check', async () => {
    const w = make()
    const items = await openMenu(w, ORG)
    expect(items).toEqual([`${ORG}2`, `${ORG2}0`, 'New organisation'])
    expect(w.get('[aria-checked="true"]').text()).toContain(ORG)
    await w.findAll('[role^="menuitem"]')[1]!.trigger('click')
    expect(ws.switchOrg).toHaveBeenCalledWith('o2')
    w.unmount()
  })

  it('opens the New organisation dialog from the organisation menu', async () => {
    const w = make()
    await openMenu(w, ORG)
    await w.findAll('[role^="menuitem"]')[2]!.trigger('click')
    expect(useShell().dialog.value).toBe('new-organisation')
    w.unmount()
  })

  it('offers only a project and an organisation under New', async () => {
    const w = make()
    expect(await openMenu(w, 'New')).toEqual(['Project', 'Organisation'])
    w.unmount()
  })

  it('leaves the API reference out of Help, and shows the version at the foot', async () => {
    const w = make()
    const help = await openMenu(w, 'Help and resources')
    expect(help).toEqual(['Documentation', 'Keyboard shortcuts?', 'Report a problem', 'Contact support'])
    expect(w.get('.gt-overflow-menu__footer').text()).toBe('Resotone v0.14.2 · self-hosted')
    w.unmount()
  })

  it('shows which optional parts are on over the version (US-R387 AC-6)', async () => {
    installation.info.value = { ...installation.info.value!, features: { email: true, singleSignOn: false, supportAddress: true } }
    const w = make()
    await openMenu(w, 'Help and resources')
    const rows = w.findAll('.gt-overflow-menu__footer dl > div').map((r) => [r.get('dt').text(), r.get('dd').text()])
    expect(rows).toEqual([['Email', 'on'], ['Single sign-on', 'off'], ['Support address', 'on']])
    w.unmount()
  })

  it('shows both versions when Studio is another than the server (US-R163 AC-3)', async () => {
    installation.studio.value = '0.14.1'
    const w = make()
    await openMenu(w, 'Help and resources')
    expect(w.get('.gt-overflow-menu__footer').text()).toBe('Server v0.14.2, Studio v0.14.1 · self-hosted')
    w.unmount()
  })

  it('says the version is not available when the installation could not be read', async () => {
    installation.info.value = null
    installation.failed.value = true
    const w = make()
    const help = await openMenu(w, 'Help and resources')
    expect(help).toEqual(['Keyboard shortcuts?'])
    expect(w.get('.gt-overflow-menu__footer').text()).toBe('Version not available')
    w.unmount()
  })
})

describe('the language of the interface (US-R011)', () => {
  it('AC-1: the user menu shows it, and opens the choice', async () => {
    me.value = { invitations: [], person: {} }
    const w = make()
    expect(await openMenu(w, ME)).toContain('Language: English')
    await w.findAll('[role^="menuitem"]').find((i) => i.text() === 'Language: English')!.trigger('click')
    expect(useShell().dialog.value).toBe('language')
    w.unmount()
  })

  it('has no choice where there is no account to keep it on', async () => {
    const w = make()
    expect((await openMenu(w, ME)).join()).not.toContain('Language')
    w.unmount()
  })
})

describe('inside a project', () => {
  it('shows the sections and the tools an admin may use', () => {
    open(orgs.value[0]!.projects[0]!)
    const w = make()
    expect(texts(w)).toEqual(expect.arrayContaining(['Media', 'Global settings', 'Components', 'Lists', 'Tags']))
    expect(w.find('[aria-label="Activity"]').exists()).toBe(true)
    expect(w.find('[aria-label="Project settings"]').exists()).toBe(true)
    w.unmount()
  })

  it('US-R100 AC-4: has Getting started first until the person dismissed it, in both menus', async () => {
    guide.state.value = { dismissed: false }
    open(orgs.value[0]!.projects[0]!)
    const w = make()
    expect(guide.load).toHaveBeenCalled()
    const word = () => w.findAll('.rz-mbar__words button').map((b) => b.text())
    expect(word()[0]).toBe('Getting started')
    await w.get('.rz-mbar__fold button').trigger('click')
    expect(w.findAll('.rz-mbar__fold [role^="menuitem"]')[0]!.text()).toBe('Getting started')
    guide.state.value = { dismissed: true }
    await w.vm.$nextTick()
    expect(word()[0]).toBe('Media')
    w.unmount()
  })

  it('US-R306: opens Getting started from Help, also when it was dismissed', async () => {
    guide.state.value = { dismissed: true }
    open(orgs.value[0]!.projects[0]!)
    const w = make()
    expect((await openMenu(w, 'Help and resources'))[0]).toBe('Getting started')
    await w.findAll('[role^="menuitem"]').find((i) => i.text() === 'Getting started')!.trigger('click')
    expect(route.query.overlay).toBe('start')
    w.unmount()
  })

  it('US-R100 AC-6: tells assistive tools which section is open, as the current page', async () => {
    open(orgs.value[0]!.projects[0]!)
    route.query = { overlay: 'tags' }
    const w = make()
    const current = () => w.findAll('[aria-current="page"]').map((b) => b.attributes('aria-label') ?? b.text())
    expect(current()).toEqual(['Tags'])
    route.query = { overlay: 'activity' }
    await w.vm.$nextTick()
    expect(current()).toEqual(['Activity'])
    expect(w.find('[aria-pressed]').exists()).toBe(false)
    w.unmount()
  })

  it('has every section and icon tool in one menu too, for a narrow screen', async () => {
    open(orgs.value[0]!.projects[0]!)
    const w = make()
    const button = w.get('.rz-mbar__fold button')
    await button.trigger('click')
    const items = w.findAll('.rz-mbar__fold [role^="menuitem"]')
    expect(items.map((i) => i.text().replace(/^✓/, ''))).toEqual(['Media', 'Global settings', 'Components', 'Lists', 'Tags', 'Activity', 'Project settings'])
    await items[4]!.trigger('click')
    expect(route.query.overlay).toBe('tags')
    w.unmount()
  })

  it('gives a viewer Project settings to read, and no project items under New', async () => {
    open(orgs.value[0]!.projects[1]!)
    const w = make()
    expect(w.find('[aria-label="Project settings"]').exists()).toBe(true)
    expect(await openMenu(w, 'New')).toEqual(['Project', 'Organisation'])
    w.unmount()
  })

  it('opens a section as an overlay and marks it', async () => {
    open(orgs.value[0]!.projects[0]!)
    const w = make()
    await w.findAll('button.rz-mi').find((b) => b.text() === 'Lists')!.trigger('click')
    expect(route.query.overlay).toBe('lists')
    await w.vm.$nextTick()
    expect(w.get('button.rz-mi.on').text()).toBe('Lists')
    await w.get('[aria-label="Activity"]').trigger('click')
    expect(route.query.overlay).toBe('activity')
    w.unmount()
  })

  it('offers no new project to someone who may not create one (US-R043)', async () => {
    ws.canCreateProject = false
    open(orgs.value[0]!.projects[0]!)
    const w = make()
    expect(await openMenu(w, P1)).toEqual([P1, P2, 'All projects'])
    w.unmount()
  })

  it('switches project, goes to all projects, and starts a new one', async () => {
    open(orgs.value[0]!.projects[0]!)
    const w = make()
    expect(await openMenu(w, P1)).toEqual([P1, P2, 'All projects', 'New project'])
    const items = () => w.findAll('[role^="menuitem"]')
    await items()[0]!.trigger('click')
    expect(ws.openProject).not.toHaveBeenCalled()
    await openMenu(w, P1)
    await items()[1]!.trigger('click')
    expect(ws.openProject).toHaveBeenCalledWith(expect.objectContaining({ id: 'p2' }))
    await openMenu(w, P1)
    await items()[2]!.trigger('click')
    expect(ws.allProjects).toHaveBeenCalled()
    await openMenu(w, P1)
    await items()[3]!.trigger('click')
    expect(useShell().dialog.value).toBe('new-project')
    w.unmount()
  })

  it('offers Leave project where the access is the person\'s own (US-R049)', async () => {
    open({ ...orgs.value[0]!.projects[1]!, via: 'direct' })
    ws.org = { ...orgs.value[0]!, role: 'member' }
    const w = make()
    expect(await openMenu(w, P2)).toContain('Leave project')
    await w.findAll('[role^="menuitem"]').find((i) => i.text() === 'Leave project')!.trigger('click')
    expect(useShell().dialog.value).toBe('leave-project')
    w.unmount()
  })

  it.each([
    ['member', 'organisation'],
    ['admin', 'direct'],
    ['owner', 'direct'],
  ] as const)('does not offer it to an organisation %s with access that is %s: they would keep it', async (role, via) => {
    open({ ...orgs.value[0]!.projects[1]!, via })
    ws.org = { ...orgs.value[0]!, role }
    const w = make()
    const items = await openMenu(w, P2)
    expect(items).toContain('All projects')
    expect(items).not.toContain('Leave project')
    w.unmount()
  })

  it('offers the API reference for the project, and opens it and the shortcuts', async () => {
    open(orgs.value[0]!.projects[0]!)
    const w = make()
    const help = await openMenu(w, 'Help and resources')
    expect(help).toContain(`API reference for ${P1}`)
    await w.findAll('[role^="menuitem"]').find((i) => i.text() === `API reference for ${P1}`)!.trigger('click')
    expect(useShell().dialog.value).toBe('api')
    await openMenu(w, 'Help and resources')
    await w.findAll('[role^="menuitem"]').find((i) => i.text().startsWith('Keyboard'))!.trigger('click')
    expect(useShell().dialog.value).toBe('shortcuts')
    await openMenu(w, 'Help and resources')
    await w.findAll('[role^="menuitem"]').find((i) => i.text() === 'Contact support')!.trigger('click')
    expect(track).toHaveBeenCalledWith('help.support_opened', { link: 'support' })
    w.unmount()
  })

  it('chooses a New item', async () => {
    open(orgs.value[0]!.projects[0]!)
    const w = make()
    expect(await openMenu(w, 'New')).toEqual(['Document', 'Upload media', 'Component or content type', 'Project', 'Organisation'])
    await w.findAll('[role^="menuitem"]')[0]!.trigger('click')
    expect(useShell().dialog.value).toBe('new-document')
    w.unmount()
  })
})

describe('search', () => {
  it('opens the palette', async () => {
    const w = make()
    await w.get('button[title="Search and go to"]').trigger('click')
    expect(useShell().palette.value).toBe(true)
    w.unmount()
  })
})

describe('me', () => {
  it('signed in: my name, My account and Log out, and never the development label', async () => {
    const w = make()
    expect(w.text()).not.toContain('Development mode')
    expect(await openMenu(w, ME)).toEqual(['My account', 'Log out'])
    await w.findAll('[role^="menuitem"]')[1]!.trigger('click')
    await new Promise((r) => setTimeout(r))
    expect(auth.signOut).toHaveBeenCalled()
    expect(navigateTo).toHaveBeenCalledWith('/login')
    w.unmount()
  })

  /** The provider can switch, and /me names these organisations. */
  function switchable(of: WorkspaceOrg[]) {
    auth.canSwitch.value = true
    me.value = { invitations: [] }
    orgs.value = of
    return make()
  }
  const without = () => orgs.value.map((o) => ({ ...o, projects: [] }))

  it.each([
    ['no organisation', () => []],
    ['an organisation and no project', without],
  ])('offers the provider\'s Switch project to who has %s (US-R058)', async (_, of) => {
    const w = switchable(of())
    expect(await openMenu(w, ME)).toEqual(['My account', 'Language: English', 'Switch project', 'Log out'])
    await w.findAll('[role^="menuitem"]')[2]!.trigger('click')
    expect(auth.switchProject).toHaveBeenCalled()
    w.unmount()
  })

  it('does not offer Switch project to who has a project, nor before that is known, nor when the provider cannot (US-R058)', async () => {
    const w = switchable(orgs.value)
    expect(await openMenu(w, ME)).not.toContain('Switch project')
    orgs.value = without()
    me.value = null
    await nextTick()
    expect(w.text()).not.toContain('Switch project')
    me.value = { invitations: [] }
    await nextTick()
    expect(w.text()).toContain('Switch project') // control
    auth.canSwitch.value = false
    await nextTick()
    expect(w.text()).not.toContain('Switch project')
    w.unmount()
  })

  it('asks about unsaved changes before it switches project at the provider', async () => {
    auth.switchProject.mockClear()
    useShell().overlayDirty.value = true
    const w = switchable(without())
    await openMenu(w, ME)
    await w.findAll('[role^="menuitem"]')[2]!.trigger('click')
    await new Promise((r) => setTimeout(r))
    expect(auth.switchProject).not.toHaveBeenCalled()
    w.unmount()
  })

  it('opens My account', async () => {
    const w = make()
    await openMenu(w, ME)
    await w.findAll('[role^="menuitem"]')[0]!.trigger('click')
    expect(navigateTo).toHaveBeenCalledWith('/account')
    w.unmount()
  })

  it('says when logging out failed, and only then', async () => {
    auth.signOut.mockRejectedValue(new Error('down'))
    const w = make()
    expect(w.find('[role="alert"]').exists()).toBe(false)
    await openMenu(w, ME)
    await w.findAll('[role^="menuitem"]')[1]!.trigger('click')
    await new Promise((r) => setTimeout(r))
    expect(w.get('[role="alert"]').text()).toBe('Logout failed. You are still logged in.')
    w.unmount()
  })

  // The control: the label the cells above look for can be seen at all.
  it('POSITIVE CONTROL: in dev mode, the development label and no account menu', () => {
    auth.enabled.value = false
    const w = make()
    expect(w.text()).toContain('Development mode')
    expect(w.findAll('button[aria-haspopup="menu"]').some((b) => b.text().includes(ME))).toBe(false)
    w.unmount()
  })
})
