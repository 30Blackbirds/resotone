// A page with unsaved changes is asked about before the project or the
// organisation changes, so "Stay" keeps the project open (US-R130).
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { navigateTo, stubNuxt } from '~/test/nuxt'
import { band, organisation } from '../../test/fake'

const mayLeavePage = vi.fn()
const pickProject = vi.fn()
const readMe = vi.fn()
const projectId = ref('p1')
const overlayDirty = ref(false)
stubNuxt()
vi.stubGlobal('mayLeavePage', mayLeavePage)
vi.stubGlobal('useShell', () => ({ overlayDirty }))
vi.stubGlobal('useResonans', () => ({ me: readMe }))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true), user: ref({}) }))
vi.stubGlobal('useSpaces', () => ({ projectId, pickProject, spaces: ref([]), activeId: ref('') }))
const { useWorkspace } = await import('./useWorkspace')

const me = {
  orgs: [
    { id: 'o1', name: organisation(0).name, role: 'owner', projects: [{ id: 'p1', name: band(0).name, role: 'admin' }] },
    { id: 'o2', name: organisation(1).name, role: 'member', projects: [] },
  ],
}
const other = { id: 'p2', name: band(1).name, orgId: 'o1', role: 'admin' as const }

beforeEach(() => {
  vi.clearAllMocks()
  useWorkspace().me.value = me as never
})

const ways: [string, string, (ws: ReturnType<typeof useWorkspace>) => Promise<void>][] = [
  ['another project', '/content', (ws) => ws.openProject(other)],
  ['all projects', '/', (ws) => ws.allProjects()],
  ['another organisation', '/', (ws) => ws.switchOrg('o2')],
]

describe('leaving a page with unsaved changes', () => {
  it.each(ways)('switches nothing when the person stays: %s', async (_, __, go) => {
    mayLeavePage.mockResolvedValue(false)
    await go(useWorkspace())
    expect(pickProject).not.toHaveBeenCalled()
    expect(navigateTo).not.toHaveBeenCalled()
  })

  it.each(ways)('switches when the person leaves: %s', async (_, to, go) => {
    mayLeavePage.mockResolvedValue(true)
    await go(useWorkspace())
    expect(pickProject).toHaveBeenCalledOnce()
    expect(navigateTo).toHaveBeenCalledWith(to)
  })
})

describe('a project the person can no longer open', () => {
  const without = { orgs: [{ ...me.orgs[0]!, projects: [] }] }

  it('goes back to the projects', async () => {
    readMe.mockResolvedValue(without)
    mayLeavePage.mockResolvedValue(true)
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
    mayLeavePage.mockResolvedValue(false)
    await ws.leaveIfGone()
    readMe.mockRejectedValueOnce(new Error('down'))
    await ws.leaveIfGone()
    expect(readMe).toHaveBeenCalledTimes(3)
    expect(navigateTo).not.toHaveBeenCalled()
    expect(ws.projectOpen.value).toBe(true)
  })

  it('keeps what was typed in a window over the page, and goes once that is closed', async () => {
    readMe.mockResolvedValue(without)
    mayLeavePage.mockResolvedValue(true)
    const ws = useWorkspace()
    overlayDirty.value = true
    await ws.leaveIfGone()
    expect(ws.projectOpen.value).toBe(true)
    expect(navigateTo).not.toHaveBeenCalled()
    overlayDirty.value = false
    await ws.leaveIfGone()
    expect(mayLeavePage).toHaveBeenLastCalledWith({ askOnce: true })
    expect(navigateTo).toHaveBeenCalledWith('/')
  })
})
