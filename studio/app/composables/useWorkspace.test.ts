// A page with unsaved changes is asked about before the project or the
// organisation changes, so "Stay" keeps the project open (US-R130).
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import { navigateTo, resetNuxt, route, stubNuxt } from '~/test/nuxt'
import { album, band, organisation } from '../../test/fake'

const pickProject = vi.fn()
const readMe = vi.fn()
const projectId = ref('p1')
const pageDirty = ref(false)
stubNuxt()
const { useLeaveGuard, useLeaveQuestion, useOverlayDirty } = await import('./useLeaveGuard')
vi.stubGlobal('useShell', () => ({ overlayDirty: useOverlayDirty() }))
const setLanguage = vi.fn(async (_code: string) => {})
const homePage = vi.fn()
vi.stubGlobal('useResonans', () => ({ me: readMe, setLanguage, homePage }))
const enabled = ref(true)
vi.stubGlobal('useAuth', () => ({ enabled, user: ref({}) }))
const config = ref<{ organisationCreation: boolean } | null>(null)
const loadConfig = vi.fn()
vi.stubGlobal('useAccounts', () => ({ config, loadConfig }))
vi.stubGlobal('useSpaces', () => ({ projectId, pickProject, spaces: ref([]), activeId: ref('') }))
const { useWorkspace } = await import('./useWorkspace')

const me = {
  orgs: [
    { id: 'o1', name: organisation(0).name, role: 'owner', projects: [{ id: 'p1', name: band(0).name, role: 'admin' }] },
    { id: 'o2', name: organisation(1).name, role: 'member', projects: [] },
  ],
}
const other = { id: 'p2', name: band(1).name, orgId: 'o1', role: 'admin' as const }

let question!: ReturnType<typeof useLeaveQuestion>
const editorOpen = ref(true)
const Editor = defineComponent({ setup: () => (useLeaveGuard(pageDirty), () => h('div')) })
const Studio = defineComponent({
  setup() {
    question = useLeaveQuestion()
    return () => (editorOpen.value ? h(Editor) : null)
  },
})
let studio: VueWrapper
beforeEach(() => {
  studio?.unmount()
  vi.clearAllMocks()
  homePage.mockResolvedValue({ documentId: null, source: 'none', document: null })
  resetNuxt()
  route.path = '/page/1'
  pageDirty.value = false
  editorOpen.value = true
  studio = mount(Studio)
  useWorkspace().me.value = me as never
})

const ways: [string, string, (ws: ReturnType<typeof useWorkspace>) => Promise<void>][] = [
  ['another project', '/content', (ws) => ws.openProject(other)],
  ['all projects', '/', (ws) => ws.allProjects()],
  ['another organisation', '/', (ws) => ws.switchOrg('o2')],
]

describe.each([
  ['a page', () => (pageDirty.value = true)],
  ['a window over the page', () => (useOverlayDirty().value = true)],
])('leaving %s with unsaved changes', (_, change) => {
  it.each(ways)('switches nothing until the person answers, or when they stay: %s', async (_, __, go) => {
    change()
    const going = go(useWorkspace())
    await flushPromises()
    expect(pickProject).not.toHaveBeenCalled()
    expect(question.asking.value).toBe('page')
    question.settle(false)
    await going
    expect(pickProject).not.toHaveBeenCalled()
    expect(navigateTo).not.toHaveBeenCalled()
  })

  it.each(ways)('switches when the person leaves, asking once: %s', async (_, to, go) => {
    change()
    const going = go(useWorkspace())
    await flushPromises()
    question.settle(true)
    await going
    expect(question.asking.value).toBeNull()
    expect(pickProject).toHaveBeenCalledOnce()
    expect(route.path).toBe(to)
  })
})

describe('where a project opens (US-R041, US-R042)', () => {
  const page = { id: 'd9', type: 'page', title: album(0).title, slug: 'home' }

  it('is its home page, asked for in that project', async () => {
    homePage.mockResolvedValue({ documentId: 'd9', source: 'setting', document: page })
    await useWorkspace().openProject(other)
    expect(homePage).toHaveBeenCalledWith('p2')
    expect(pickProject).toHaveBeenCalledWith({ id: 'p2', name: other.name })
    expect(route.path).toBe('/page/d9')
  })

  it('is where the editor of the open project opens, too', async () => {
    await useWorkspace().openHome()
    expect(homePage).toHaveBeenCalledWith('p1')
    expect(route.path).toBe('/content')
  })

  it.each([
    ['has none', () => homePage.mockResolvedValue({ documentId: null, source: 'none', document: null })],
    ['cannot say', () => homePage.mockRejectedValue(new Error('down'))],
  ])('is its content when it %s', async (_, answer) => {
    answer()
    await useWorkspace().openProject(other)
    expect(route.path).toBe('/content')
  })

  it('is its content while its role asks for a second sign-in step (US-R015)', async () => {
    await useWorkspace().openProject({ ...other, needsSecondStep: true })
    expect(homePage).not.toHaveBeenCalled()
    expect(pickProject).toHaveBeenCalledWith({ id: 'p2', name: other.name })
    expect(route.path).toBe('/content')
  })

  it('is its content in a window too narrow for the editor', async () => {
    homePage.mockResolvedValue({ documentId: 'd9', source: 'setting', document: page })
    const width = vi.spyOn(window, 'innerWidth', 'get').mockReturnValue(767)
    await useWorkspace().openProject(other)
    width.mockRestore()
    expect(route.path).toBe('/content')
  })
})

describe('a project the person can no longer open', () => {
  const without = { orgs: [{ ...me.orgs[0]!, projects: [] }] }

  it('goes back to the projects', async () => {
    readMe.mockResolvedValue(without)
    const ws = useWorkspace()
    await Promise.all([ws.leaveIfGone(), ws.leaveIfGone()])
    expect(readMe).toHaveBeenCalledOnce()
    expect(pickProject).toHaveBeenCalledWith(null)
    expect(navigateTo).toHaveBeenCalledWith('/')
    expect(ws.projectOpen.value).toBe(false)
  })

  it('stays when only a page was missing, when unsaved text is kept, and when nobody can tell', async () => {
    const ws = useWorkspace()
    readMe.mockResolvedValueOnce(me)
    await ws.leaveIfGone()
    readMe.mockResolvedValueOnce(without)
    pageDirty.value = true
    const asked = ws.leaveIfGone()
    await flushPromises()
    question.settle(false)
    await asked
    readMe.mockRejectedValueOnce(new Error('down'))
    await ws.leaveIfGone()
    expect(readMe).toHaveBeenCalledTimes(3)
    expect(navigateTo).not.toHaveBeenCalled()
    expect(ws.projectOpen.value).toBe(true)
  })

  it('asks anew once the page the person stayed on is left', async () => {
    const ws = useWorkspace()
    readMe.mockResolvedValue(without)
    pageDirty.value = true
    const asked = ws.leaveIfGone()
    await flushPromises()
    question.settle(false)
    await asked
    // They leave it themselves; it goes with what was typed in it.
    const going = navigateTo('/content')
    await flushPromises()
    question.settle(true)
    await going
    editorOpen.value = false
    await flushPromises()
    await ws.leaveIfGone()
    expect(route.path).toBe('/')
    expect(ws.projectOpen.value).toBe(false)
  })

  it('keeps what was typed in a window over the page, and goes once that is closed', async () => {
    readMe.mockResolvedValue(without)
    const ws = useWorkspace()
    useOverlayDirty().value = true
    await ws.leaveIfGone()
    expect(ws.projectOpen.value).toBe(true)
    expect(navigateTo).not.toHaveBeenCalled()
    useOverlayDirty().value = false
    await ws.leaveIfGone()
    expect(navigateTo).toHaveBeenCalledWith('/')
  })
})

describe('who may create organisations', () => {
  it('follows what the installation says (US-R020, US-R022)', () => {
    const ws = useWorkspace()
    config.value = { organisationCreation: true }
    expect(ws.canCreateOrg.value).toBe(true)
    config.value = { organisationCreation: false }
    expect(ws.canCreateOrg.value).toBe(false)
    config.value = null
    expect(ws.canCreateOrg.value).toBe(false)
  })

  it('knows it before it shows where the person is, so no button comes and goes', async () => {
    let answer!: () => void
    loadConfig.mockReturnValueOnce(new Promise<void>((done) => (answer = done)))
    readMe.mockResolvedValue(me)
    const ws = useWorkspace()
    ws.me.value = null
    const loading = ws.loadMe()
    await flushPromises()
    expect(ws.me.value).toBeNull()
    answer()
    await loading
    expect(ws.me.value).toEqual(me)
  })
})

it('opens an organisation\'s projects even when it is the open one', async () => {
  projectId.value = ''
  const ws = useWorkspace()
  await ws.openOrg('o1')
  navigateTo.mockClear()
  await ws.switchOrg('o1')
  expect(navigateTo).not.toHaveBeenCalled()
  await ws.openOrg('o1')
  expect(navigateTo).toHaveBeenCalledWith('/')
  projectId.value = 'p1'
})

describe('ending one\'s own access (US-R026, US-R031, US-R045, US-R049)', () => {
  const act = vi.fn(async () => {})

  it('does it, reads what is left, and goes to the projects', async () => {
    readMe.mockResolvedValue({ orgs: [me.orgs[1]!] })
    const ws = useWorkspace()
    expect(await ws.endAccess(act)).toBe(true)
    expect(act).toHaveBeenCalledOnce()
    expect(pickProject).toHaveBeenCalledWith(null)
    expect(ws.org.value?.id).toBe('o2')
    expect(localStorage.getItem('resotone.activeOrg')).toBeNull()
    expect(route.path).toBe('/')
  })

  it('stays in the organisation when only the project is gone', async () => {
    readMe.mockResolvedValue({ orgs: [me.orgs[1]!, { ...me.orgs[0]!, projects: [] }] })
    const ws = useWorkspace()
    await ws.endAccess(act)
    projectId.value = ''
    expect(ws.org.value?.id).toBe('o1')
    projectId.value = 'p1'
  })

  it('does nothing until the person answers about unsaved changes, or when they stay', async () => {
    pageDirty.value = true
    const ending = useWorkspace().endAccess(act)
    await flushPromises()
    expect(act).not.toHaveBeenCalled()
    question.settle(false)
    expect(await ending).toBe(false)
    expect(act).not.toHaveBeenCalled()
    expect(navigateTo).not.toHaveBeenCalled()
  })

  it('stays, and asks about the changes again, when it was refused', async () => {
    pageDirty.value = true
    const ws = useWorkspace()
    const ending = ws.endAccess(() => Promise.reject(new Error('refused')))
    await flushPromises()
    question.settle(true)
    await expect(ending).rejects.toThrow('refused')
    expect(pickProject).not.toHaveBeenCalled()
    const again = ws.allProjects()
    await flushPromises()
    expect(question.asking.value).toBe('page')
    question.settle(false)
    await again
  })

  it('follows a project that was moved, without leaving it', async () => {
    readMe.mockResolvedValue({ orgs: [{ ...me.orgs[0]!, projects: [] }, { ...me.orgs[1]!, projects: me.orgs[0]!.projects }] })
    const ws = useWorkspace()
    await ws.moved('o2')
    expect(ws.org.value?.id).toBe('o2')
    expect(ws.projectOpen.value).toBe(true)
    expect(navigateTo).not.toHaveBeenCalled()
  })
})

describe('US-R011 AC-5: the language of the interface', () => {
  it('is kept on the account, and used at once', async () => {
    const ws = useWorkspace()
    ws.me.value = { ...me, person: { id: 'u1' } } as never
    await ws.chooseLanguage('da')
    expect(setLanguage).toHaveBeenCalledWith('da')
    expect(useWorkspace().me.value?.person).toEqual({ id: 'u1', language: 'da' })
  })

  it('stays as it was when it could not be saved', async () => {
    const ws = useWorkspace()
    ws.me.value = { ...me, person: { id: 'u1', language: 'en' } } as never
    setLanguage.mockRejectedValueOnce(new Error('down'))
    await expect(ws.chooseLanguage('da')).rejects.toThrow()
    expect(useWorkspace().me.value?.person.language).toBe('en')
  })
})

describe('US-R319: a project that is being copied', () => {
  const copying = { id: 'p9', name: band(2).name, role: 'admin', copying: { from: 'p1', percent: 3 } }
  const having = (...projects: object[]) => ({ orgs: [{ ...me.orgs[0]!, projects }] }) as never
  const source = me.orgs[0]!.projects[0]!
  beforeEach(() => (projectId.value = 'p9'))
  afterEach(() => (projectId.value = 'p1'))

  it('gives nobody a role in it, and opens without asking for its home page', async () => {
    const ws = useWorkspace()
    ws.me.value = having(copying)
    expect(ws.role.value).toBeNull()
    await ws.openProject(ws.project.value!)
    expect(homePage).not.toHaveBeenCalled()
    expect(route.path).toBe('/content')
  })

  it('is followed until it is ready, and then has its role', async () => {
    const ws = useWorkspace()
    ws.me.value = having(source, copying)
    readMe.mockResolvedValue(having(source, { ...copying, copying: { from: 'p1', percent: 60 } }))
    await ws.followCopy()
    expect(ws.project.value?.copying?.percent).toBe(60)
    readMe.mockResolvedValue(having(source, { ...copying, copying: undefined }))
    await ws.followCopy()
    expect(ws.role.value).toBe('admin')
    await ws.followCopy() // there is nothing left to follow
    expect(readMe).toHaveBeenCalledTimes(2)
    expect(navigateTo).not.toHaveBeenCalled()
  })

  it.each([
    ['where it was started, which says why', [source], { id: 'p1', name: source.name }, '/content', { overlay: 'settings', tab: 'danger' }],
    ['the projects, when the person cannot open that', [], null, '/', {}],
  ])('that failed is left for %s', async (_, left, picked, path, query) => {
    const ws = useWorkspace()
    ws.me.value = having(source, copying)
    readMe.mockResolvedValue(having(...left))
    await ws.followCopy()
    expect(pickProject).toHaveBeenCalledWith(picked)
    expect(route).toMatchObject({ path, query })
  })

  it('is not left when the person has gone to another meanwhile', async () => {
    const ws = useWorkspace()
    ws.me.value = having(source, copying)
    readMe.mockImplementation(async () => ((projectId.value = 'p1'), having(source)))
    await ws.followCopy()
    expect(pickProject).not.toHaveBeenCalled()
  })
})
