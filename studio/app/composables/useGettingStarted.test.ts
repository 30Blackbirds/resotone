// What happens to a mark, a choice and Dismiss when they are saved, and when
// they are not (US-R300, US-R302, US-R306).
import { flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { resetNuxt, stubNuxt } from '~/test/nuxt'
import type { GettingStarted } from '~/utils/gettingStarted'

const toast = vi.hoisted(() => ({ error: vi.fn() }))
vi.mock('@grundtone/vue', async (real) => ({ ...(await real<object>()), useToast: () => toast }))
stubNuxt()
const project = ref<{ id: string } | null>({ id: 'p1' })
const role = ref<string | null>('editor')
vi.stubGlobal('useWorkspace', () => ({ project, role }))
const stored = (more: Partial<GettingStarted> = {}): GettingStarted => ({ done: ['page'], source: '', framework: '', dismissed: false, ...more })
const api = { gettingStarted: vi.fn(async () => stored()), updateGettingStarted: vi.fn(), dismissGettingStarted: vi.fn() }
vi.stubGlobal('useResonans', () => api)
const { useGettingStarted } = await import('./useGettingStarted')

/** A call the test answers itself. */
function held(fn: ReturnType<typeof vi.fn>) {
  let answer!: { yes: () => void; no: () => void }
  fn.mockReturnValueOnce(new Promise<void>((yes, no) => (answer = { yes, no: () => no(new Error('down')) })))
  return answer
}
async function guide() {
  const g = useGettingStarted()
  await g.load()
  return g
}
beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  api.updateGettingStarted.mockResolvedValue({})
  api.dismissGettingStarted.mockResolvedValue(undefined)
  project.value = { id: 'p1' }
  role.value = 'editor'
})

describe('reading it', () => {
  it('is one state for all who ask, and only for the open project', async () => {
    await guide()
    expect(useGettingStarted().state.value).toEqual(stored())
    project.value = { id: 'p2' }
    expect(useGettingStarted().state.value).toBeNull()
  })

  it('drops an answer for a project that was left', async () => {
    let answer!: (s: GettingStarted) => void
    api.gettingStarted.mockReturnValueOnce(new Promise((r) => (answer = r)))
    const g = useGettingStarted()
    const reading = g.load()
    project.value = { id: 'p2' }
    answer(stored())
    await reading
    project.value = { id: 'p1' }
    expect(g.state.value).toBeNull()
  })

  it('says when it failed, and asks nothing outside a project or in one with no role', async () => {
    api.gettingStarted.mockRejectedValueOnce(new Error('down'))
    const g = await guide()
    expect(g.failed.value).toBe(true)
    await g.load()
    expect(g.failed.value).toBe(false)
    api.gettingStarted.mockClear()
    role.value = null
    await g.load()
    project.value = null
    await g.load()
    expect(g.failed.value).toBe(false)
    expect(api.gettingStarted).not.toHaveBeenCalled()
  })
})

describe('a mark', () => {
  it('shows at once, and sends only itself', async () => {
    const g = await guide()
    const call = held(api.updateGettingStarted)
    const saving = g.mark(['app'], true)
    expect(g.state.value!.done).toEqual(['page', 'app'])
    call.yes()
    expect(await saving).toBe(true)
    expect(api.updateGettingStarted).toHaveBeenCalledWith({ done: { app: true } })
    await g.mark(['page'], false)
    expect(g.state.value!.done).toEqual(['app'])
  })

  it('is taken back when it could not be saved, and no other mark with it', async () => {
    const g = await guide()
    const call = held(api.updateGettingStarted)
    const saving = g.mark(['app', 'page'], true)
    await g.mark(['team'], true)
    call.no()
    expect(await saving).toBe(false)
    expect(g.state.value!.done).toEqual(['page', 'team'])
    expect(toast.error).toHaveBeenCalledWith('Could not save, try again')
  })

  it('changes nothing in a project opened since', async () => {
    const g = await guide()
    const call = held(api.updateGettingStarted)
    const saving = g.mark(['app'], true)
    project.value = { id: 'p2' }
    await g.load()
    call.no()
    await saving
    expect(g.state.value!.done).toEqual(['page'])
  })

  it('does nothing without a project', async () => {
    project.value = null
    expect(await useGettingStarted().mark(['app'], true)).toBe(false)
    expect(api.updateGettingStarted).not.toHaveBeenCalled()
  })
})

describe('the choice of site and framework', () => {
  it('is saved for the project, and taken back when it could not be', async () => {
    const g = await guide()
    await g.choose({ framework: 'astro' })
    expect(api.updateGettingStarted).toHaveBeenCalledWith({ framework: 'astro' })
    api.updateGettingStarted.mockRejectedValueOnce(new Error('down'))
    await g.choose({ framework: 'next' })
    expect(g.state.value!.framework).toBe('astro')
  })

  it('shows a Viewer the other code and saves nothing', async () => {
    role.value = 'viewer'
    const g = await guide()
    await g.choose({ source: 'existing' })
    expect(g.state.value!.source).toBe('existing')
    expect(g.canMark.value).toBe(false)
    expect(api.updateGettingStarted).not.toHaveBeenCalled()
  })
})

it('is dismissed only once that is saved', async () => {
  const g = await guide()
  const call = held(api.dismissGettingStarted)
  const saving = g.setDismissed(true)
  expect(g.state.value!.dismissed).toBe(false)
  call.yes()
  await saving
  await flushPromises()
  expect(g.state.value!.dismissed).toBe(true)
  api.dismissGettingStarted.mockRejectedValueOnce(new Error('down'))
  expect(await g.setDismissed(false)).toBe(false)
  expect(g.state.value!.dismissed).toBe(true)
})
