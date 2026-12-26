// Where the second sign-in step is asked for, and that only the button sends
// anybody away (US-R015).
import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, ref } from 'vue'
import { navigateTo, plugins, resetNuxt, route, stubNuxt, track } from '~/test/nuxt'

stubNuxt()
const kind = ref<'sso' | 'account'>('sso')
const stepAsked = ref(false)
const signInWithStep = vi.fn()
const project = ref<{ needsSecondStep?: boolean } | null>(null)
const org = ref<{ needsSecondStep?: boolean } | null>(null)
const leave = vi.fn(async () => true)
const loadMe = vi.fn(async () => {})
vi.mock('~/composables/useLeaveGuard', () => ({ mayLeavePage: () => leave() }))
const shellDialog = ref<string | null>(null)
vi.stubGlobal('useShell', () => ({ dialog: shellDialog }))
vi.stubGlobal('useAuth', () => ({ kind, stepAsked, signInWithStep }))
vi.stubGlobal('useWorkspace', () => ({ project: computed(() => project.value), org: computed(() => org.value), loadMe }))
const { isSecondStepRefusal, useSecondStep } = await import('./useSecondStep')
vi.stubGlobal('useSecondStep', useSecondStep)
const Notice = (await import('~/components/shell/SecondStepNotice.vue')).default

beforeEach(() => {
  resetNuxt()
  kind.value = 'sso'
  stepAsked.value = false
  project.value = null
  org.value = null
  leave.mockResolvedValue(true)
  signInWithStep.mockClear()
  loadMe.mockClear()
})

describe('where it is needed', () => {
  const at = (path: string) => {
    route.path = path
    const s = useSecondStep()
    return [s.needed.value, s.inPlaceOfPage.value]
  }
  it('follows the open project, and the organisation on its own pages', () => {
    org.value = { needsSecondStep: false }
    project.value = { needsSecondStep: true }
    expect(at('/content')).toEqual([true, true])
    expect(at('/')).toEqual([false, false])
    expect(at('/organization')).toEqual([false, false])
  })
  it('says it inside the overview, which must open to leave a project', () => {
    org.value = { needsSecondStep: true }
    expect(at('/')).toEqual([true, false])
    expect(at('/organization')).toEqual([true, true])
  })
  it("leaves the person's own pages open", () => {
    org.value = { needsSecondStep: true }
    expect(at('/account')).toEqual([false, false])
    expect(at('/profile')).toEqual([false, false])
  })
  it('asks nothing of a project whose role does not need it', () => {
    org.value = { needsSecondStep: true }
    project.value = { needsSecondStep: false }
    expect(at('/content')).toEqual([false, false])
  })
})

describe('a refused call', () => {
  it('is known by its code, not by 403 alone', () => {
    expect(isSecondStepRefusal({ statusCode: 403, data: { code: 'second_step_required' } })).toBe(true)
    expect(isSecondStepRefusal({ status: 403, data: { error: 'requires role admin' } })).toBe(false)
    expect(isSecondStepRefusal({ status: 409, data: { code: 'second_step_required' } })).toBe(false)
    expect(isSecondStepRefusal(new Error('no connection'))).toBe(false)
  })
  it('opens the dialog, unless the page already says it', () => {
    const s = useSecondStep()
    s.refused()
    expect(s.dialog.value).toBe(true)
    s.dialog.value = false
    project.value = { needsSecondStep: true }
    s.refused()
    expect(s.dialog.value).toBe(false)
    expect(signInWithStep).not.toHaveBeenCalled()
  })
})

describe('the way on', () => {
  const open = () => mount(Notice, { global: { plugins: [plugins] } })
  it('sends the person to the provider and back to where they were', async () => {
    window.history.replaceState({}, '', '/page/1?overlay=media#x')
    const w = open()
    expect(w.text()).toContain('asks for a second step')
    expect(signInWithStep).not.toHaveBeenCalled()
    await w.get('button').trigger('click')
    await vi.waitFor(() => expect(signInWithStep).toHaveBeenCalledWith('/page/1?overlay=media#x'))
    expect(track).toHaveBeenCalledWith('account.second_step_started')
  })
  it('stays when unsaved changes are kept', async () => {
    leave.mockResolvedValue(false)
    await open().get('button').trigger('click')
    await Promise.resolve()
    expect(signInWithStep).not.toHaveBeenCalled()
  })
  it('says so when the provider sent them back without it, and sends nobody by itself', () => {
    stepAsked.value = true
    const w = open()
    expect(w.text()).toContain('You came back without a second step that counts here.')
    expect(w.get('button').text()).toBe('Try again')
    expect(signInWithStep).not.toHaveBeenCalled()
  })
  it('takes a Resotone account to My account to set an app up, and back to where they were (US-R016)', async () => {
    kind.value = 'account'
    window.history.replaceState({}, '', '/page/1?overlay=media')
    const step = useSecondStep()
    step.dialog.value = true
    shellDialog.value = 'new-organisation'
    leave.mockResolvedValue(false)
    await step.start()
    expect(navigateTo).not.toHaveBeenCalled()
    leave.mockResolvedValue(true)
    await step.start()
    expect(navigateTo).toHaveBeenCalledWith({ path: '/account', query: { setup: '1', next: '/page/1?overlay=media' } })
    expect([step.dialog.value, shellDialog.value]).toEqual([false, null])
    expect(signInWithStep).not.toHaveBeenCalled()
  })
  it('reads the roles again once the code was given, before the window closes', async () => {
    const step = useSecondStep()
    step.dialog.value = true
    loadMe.mockImplementationOnce(async () => void expect(step.dialog.value).toBe(true))
    await step.used()
    expect(loadMe).toHaveBeenCalledOnce()
    expect(step.dialog.value).toBe(false)
  })
})
