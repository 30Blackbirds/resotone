// The second sign-in step of a Resotone account in Studio (US-R016): setting an
// app up, changing it, giving the code in a session and at sign-in.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { navigateTo, plugins, resetNuxt, route, stubNuxt, track } from '~/test/nuxt'
import { organisation } from '../../../test/fake'

const downloadBlob = vi.hoisted(() => vi.fn())
vi.mock('@grundtone/utils', async (real) => ({ ...(await real<object>()), downloadBlob }))
stubNuxt()
vi.stubGlobal('useHead', vi.fn())
vi.stubGlobal('definePageMeta', vi.fn())

const { nextPath, refusalText, useAccountForm } = await import('~/composables/useAccounts')
const { useStepForm } = await import('~/composables/useStepForm')
const CODES = Array.from({ length: 10 }, (_, i) => `code-000${i}`)
const APP = { secret: 'THEKEY', uri: 'otpauth://totp/x', qr: 'data:image/png;base64,AAAA', expiresAt: '2030-01-01T00:00:00Z' }
const api = {
  myAccount: vi.fn(),
  startApp: vi.fn(),
  confirmApp: vi.fn(),
  removeApp: vi.fn(),
  newRecoveryCodes: vi.fn(),
  confirmStep: vi.fn(),
}
const loadMe = vi.fn(async () => {})
const start = vi.fn()
const used = vi.fn()
const raw = vi.fn()
vi.stubGlobal('$fetch', Object.assign(vi.fn(), { raw }))
const signedIn = vi.fn()
for (const [name, value] of Object.entries({
  nextPath,
  refusalText,
  useStepForm,
  useAccountForm,
  useResonans: () => api,
  useAccounts: () => ({ config: ref({ installation: organisation(0).name }) }),
  useAuth: () => ({ signedIn }),
  useWorkspace: () => ({ loadMe }),
  useSecondStep: () => ({ start, used }),
}))
  vi.stubGlobal(name, value)

const AccountCodeField = (await import('./CodeField.vue')).default
const AccountAppDialog = (await import('./AppDialog.vue')).default
const SignInCodes = (await import('./SignInCodes.vue')).default
const StepHere = (await import('./StepHere.vue')).default
const Code = (await import('~/pages/login/code.vue')).default
const global = {
  plugins: [plugins],
  components: { AccountCodeField, AccountAppDialog },
  stubs: { teleport: true, transition: true, AuthFrame: { props: ['heading', 'lead'], template: '<main><h1>{{ heading }}</h1><p>{{ lead }}</p><slot /></main>' } },
}
const refusal = (statusCode: number, code: string, headers = {}) => Object.assign(new Error(code), { statusCode, data: { code }, response: { headers: new Headers(headers) } })
let w: VueWrapper
const button = (text: string) => w.findAll('button').find((b) => b.text() === text)
async function press(text: string) {
  await button(text)!.trigger('click')
  await flushPromises()
}
/** The first of the six boxes for a code: a password manager fills that one. */
const digits = () => w.get('[role="group"][aria-label="Code from your app"]')
async function fill(name: string, value: string) {
  if (name === 'code') return digits().get('input').setValue(value)
  await w.get(`input[name="${name}"]`).setValue(value)
}
async function submit() {
  await w.get('form').trigger('submit')
  await flushPromises()
}
const none = { available: true, setUp: false, recoveryCodesLeft: 0 }
const has = { available: true, setUp: true, since: '2026-01-02T00:00:00Z', recoveryCodesLeft: 9 }
async function open(app: object, query = {}) {
  route.query = query
  w = mount(SignInCodes, { props: { app: app as never }, global, attachTo: document.body })
  await flushPromises()
}

beforeEach(() => {
  resetNuxt()
  vi.clearAllMocks()
  api.startApp.mockResolvedValue(APP)
  api.confirmApp.mockResolvedValue(CODES)
  api.newRecoveryCodes.mockResolvedValue(CODES)
  api.removeApp.mockResolvedValue({})
  api.confirmStep.mockResolvedValue({})
})
afterEach(() => w?.unmount())

describe('the code field', () => {
  const field = (props = {}) => (w = mount(AccountCodeField, { props: { modelValue: '', ...props }, global, attachTo: document.body }))
  it('lets the phone and the password manager fill a code from an app', () => {
    const input = field({ errorText: 'That code did not work.' }).get('input')
    expect(input.attributes()).toMatchObject({ autocomplete: 'one-time-code', inputmode: 'numeric', 'aria-invalid': 'true' })
    expect(w.get('[role="alert"]').text()).toBe('That code did not work.')
    expect(w.get('label').attributes('for')).toBe(input.attributes('id'))
  })
  it('has six named boxes, which one autofilled or pasted code fills', async () => {
    field()
    const boxes = w.findAll('input:not([type="hidden"])')
    expect(w.get('input[type="hidden"]').attributes('name')).toBe('app-code')
    expect(boxes.map((b) => b.attributes('aria-label'))).toEqual([1, 2, 3, 4, 5, 6].map((n) => `Digit ${n} of 6`))
    expect(boxes.every((b) => b.attributes('aria-required') === 'true')).toBe(true)
    await boxes[0]!.setValue('123456')
    expect(w.emitted('update:modelValue')!.at(-1)).toEqual(['123456'])
    const paste = new Event('paste', { bubbles: true, cancelable: true })
    Object.defineProperty(paste, 'clipboardData', { value: { getData: () => '654 321' } })
    boxes[2]!.element.dispatchEvent(paste)
    expect(w.emitted('update:modelValue')!.at(-1)).toEqual(['654321'])
  })
  it('takes a recovery code instead, with letters, and not where only the app will do', async () => {
    field({ modelValue: '12', errorText: 'That code did not work.' })
    await press('Use a recovery code instead')
    const input = w.get('input')
    expect(input.attributes('inputmode')).toBeUndefined()
    expect(w.find('[role="alert"]').exists()).toBe(false)
    await w.setProps({ errorText: '' })
    await w.setProps({ errorText: 'That code did not work.' })
    expect(w.find('[role="alert"]').exists()).toBe(true)
    expect(document.activeElement).toBe(input.element)
    expect(input.attributes('autocomplete')).toBe('off')
    expect(w.emitted('update:modelValue')!.at(-1)).toEqual([''])
    w.unmount()
    field({ appOnly: true })
    expect(w.find('button').exists()).toBe(false)
  })
})

describe('setting an app up', () => {
  it('asks for the password, shows the QR code and the key, and then the recovery codes once', async () => {
    await open(none)
    await press('Set up an app')
    expect(w.find('[role="group"]').exists()).toBe(false)
    await vi.waitFor(() => expect(document.activeElement).toBe(w.get('input[name="current-password"]').element))
    await fill('current-password', 'pw')
    await submit()
    expect(api.startApp).toHaveBeenCalledWith({ currentPassword: 'pw' })
    expect(w.get('img').attributes('src')).toBe(APP.qr)
    expect(w.text()).toContain(APP.secret)
    expect(document.activeElement?.hasAttribute('data-start')).toBe(true)
    api.confirmApp.mockRejectedValueOnce(refusal(403, 'code'))
    await fill('code', '000000')
    await submit()
    expect(w.get('[role="alert"]').text()).toContain('That code did not work.')
    await fill('code', '123456')
    await submit()
    expect(api.confirmApp).toHaveBeenLastCalledWith('123456')
    expect(w.text()).not.toContain(APP.secret)
    expect(w.findAll('li').map((l) => l.text())).toEqual(CODES)
    expect(w.findAll('button').find((b) => b.text() === 'Download')!.find('svg').exists()).toBe(true)
    await press('Download')
    expect(downloadBlob).toHaveBeenCalledWith(expect.any(Blob), 'recovery-codes.txt')
    // Escape does not lose them.
    await w.get('[role="dialog"]').trigger('keydown', { key: 'Escape' })
    expect(w.findAll('li')).toHaveLength(10)
    await press('I have saved them')
    expect(w.find('[role="dialog"]').exists()).toBe(false)
    expect(w.emitted('changed')).toHaveLength(1)
    expect(track.mock.calls).toEqual([['account.app_set_up']])
  })

  it('opens at once for a role that needs it, and goes back there', async () => {
    await open(none, { setup: '1', next: '/content?type=page' })
    await fill('current-password', 'pw')
    await submit()
    await fill('code', '123456')
    await submit()
    expect(navigateTo).not.toHaveBeenCalled()
    await press('I have saved them')
    expect(loadMe).toHaveBeenCalledOnce()
    expect(navigateTo).toHaveBeenCalledWith('/content?type=page')
  })

  it('says why not: a wrong password at its field, the rest above the button', async () => {
    await open(none)
    await press('Set up an app')
    api.startApp.mockRejectedValueOnce(refusal(403, 'current_password'))
    await submit()
    expect(w.findAll('[role="alert"]').map((a) => a.text())).toEqual(['Your current password is wrong.'])
    api.startApp.mockRejectedValueOnce(refusal(429, 'throttled', { 'retry-after': '180' }))
    await submit()
    expect(w.get('[role="alert"]').text()).toBe('Too many attempts. Try again in 3 min.')
    await w.get('[role="dialog"]').trigger('keydown', { key: 'Escape' })
    expect(w.find('[role="dialog"]').exists()).toBe(false)
  })

  it.each([
    ['the wait after a reset', { ...none, waitUntil: '2026-01-03T10:00:00Z' }, 'an app can be set up from'],
    ['an installation without it', { ...none, available: false }, 'has not turned on codes from an app'],
  ])('is not offered during %s', async (_, app, text) => {
    await open(app, { setup: '1' })
    expect(w.text()).toContain(text)
    expect(w.findAll('button')).toHaveLength(0)
  })
})

describe('changing the app', () => {
  it('asks for a code too, and removes it', async () => {
    await open(has)
    expect(w.text()).toContain('9')
    await press('Remove app')
    await fill('current-password', 'pw')
    await fill('code', '123456')
    await submit()
    expect(api.removeApp).toHaveBeenCalledWith({ currentPassword: 'pw', code: '123456' })
    expect(w.emitted('changed')).toHaveLength(1)
  })
  it('makes new recovery codes, and warns when few are left', async () => {
    await open({ ...has, recoveryCodesLeft: 2 })
    expect(w.text()).toContain('You have few recovery codes left.')
    await press('New recovery codes')
    await fill('current-password', 'pw')
    await fill('code', '123456')
    await submit()
    expect(w.findAll('li')).toHaveLength(10)
    expect(api.startApp).not.toHaveBeenCalled()
  })
  it('replaces it, but only where a new one can be made', async () => {
    await open(has)
    await press('Replace app')
    await fill('current-password', 'pw')
    await fill('code', '123456')
    await submit()
    expect(api.startApp).toHaveBeenCalledWith({ currentPassword: 'pw', code: '123456' })
    w.unmount()
    await open({ ...has, available: false })
    expect(button('Replace app')).toBeUndefined()
    expect(button('Remove app')).toBeDefined()
  })
})

describe('a role that asks for the step', () => {
  async function here(app: object | Error) {
    if (app instanceof Error) api.myAccount.mockRejectedValue(app)
    else api.myAccount.mockResolvedValue({ app })
    w = mount(StepHere, { global, attachTo: document.body })
    await flushPromises()
  }
  it('takes the code there when an app is set up', async () => {
    await here(has)
    api.confirmStep.mockRejectedValueOnce(refusal(403, 'code'))
    await fill('code', '000000')
    await submit()
    expect(used).not.toHaveBeenCalled()
    await fill('code', '123456')
    await submit()
    expect(api.confirmStep).toHaveBeenLastCalledWith('123456')
    expect(used).toHaveBeenCalledOnce()
  })
  it('leads to setting one up', async () => {
    await here(none)
    await press('Set up an app')
    expect(start).toHaveBeenCalledOnce()
  })
  it.each([
    ['when it can be set up', { ...none, waitUntil: '2026-01-03T10:00:00Z' }, 'an app can be set up from'],
    ['who can turn it on', { ...none, available: false }, 'Ask its administrator'],
    ['that it could not ask', new Error('down'), 'Your account could not be loaded.'],
  ])('says %s', async (_, app, text) => {
    await here(app)
    expect(w.text()).toContain(text)
    expect(w.findAll('button')).toHaveLength(0)
  })
})

describe('the code at sign-in', () => {
  const answers = (status: number, data: object) => raw.mockResolvedValueOnce({ ok: status < 300, status, _data: data, headers: new Headers() })
  // The real one, which the form uses.
  beforeEach(async () => {
    const real = await import('~/composables/useAccounts')
    vi.stubGlobal('useAccounts', real.useAccounts)
    route.query = { next: '/content' }
    w = mount(Code, { global, attachTo: document.body })
  })
  it('signs in and goes on to where the person was going', async () => {
    answers(403, { code: 'code' })
    await fill('code', '000000')
    await submit()
    expect(w.findAll('[role="alert"]')).toHaveLength(1)
    expect(navigateTo).not.toHaveBeenCalled()
    answers(200, { user: { sub: 'u1' } })
    await fill('code', '123456')
    await submit()
    expect(raw).toHaveBeenLastCalledWith('/auth/account/second-step', expect.objectContaining({ body: { code: '123456' } }))
    expect(navigateTo).toHaveBeenCalledWith('/content')
  })
  it('starts over when it took too long', async () => {
    answers(410, { code: 'sign_in_expired' })
    await submit()
    expect(w.get('[role="alert"]').text()).toBe('This sign-in took too long. Sign in again.')
    expect(w.find('input').exists()).toBe(false)
    await press('Back to sign in')
    expect(navigateTo).toHaveBeenCalledWith({ path: '/login', query: { next: '/content' } })
  })
})
