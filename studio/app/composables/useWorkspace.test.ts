// A page with unsaved changes is asked about before the project or the
// organisation changes, so "Stay" keeps the project open (US-R130).
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { navigateTo, stubNuxt } from '~/test/nuxt'
import { band, organisation } from '../../test/fake'

const mayLeavePage = vi.fn()
const pickProject = vi.fn()
const projectId = ref('p1')
stubNuxt()
vi.stubGlobal('mayLeavePage', mayLeavePage)
vi.stubGlobal('useAuth', () => ({ enabled: ref(true), user: ref({}) }))
vi.stubGlobal('useSpaces', () => ({ projectId, pickProject, spaces: ref([]), activeId: ref('') }))
const { useWorkspace } = await import('./useWorkspace')

const me = {
  organisations: [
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
