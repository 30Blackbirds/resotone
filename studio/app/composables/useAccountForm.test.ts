// One account action, as the screens run it: a refusal is an answer with its
// code and a sentence, never a throw; a sign-in tells useAuth who it is.
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { person } from '../../test/fake'

const maja = person(0)

// Vue is Nuxt's, not Studio's own dependency: plain stand-ins are enough here.
const ref = <T>(value: T) => ({ value })
const computed = <T>(get: () => T) => ({
  get value() {
    return get()
  },
})
const states = new Map<string, { value: unknown }>()
const raw = vi.fn()
const signedIn = vi.fn()
vi.stubGlobal('ref', ref)
vi.stubGlobal('computed', computed)
vi.stubGlobal('useRuntimeConfig', () => ({ public: {} }))
vi.stubGlobal('useState', (key: string, init: () => unknown) => {
  if (!states.has(key)) states.set(key, ref(init()))
  return states.get(key)
})
vi.stubGlobal('$fetch', Object.assign(vi.fn(), { raw }))
vi.stubGlobal('useAuth', () => ({ signedIn }))
const { useT } = await import('./useT')
vi.stubGlobal('useT', useT)
const accounts = await import('./useAccounts')
vi.stubGlobal('useAccounts', accounts.useAccounts)

const answer = (status: number, data: unknown, headers: Record<string, string> = {}) =>
  raw.mockResolvedValue({ ok: status < 300, status, _data: data, headers: new Headers(headers) })

beforeEach(() => {
  states.clear()
  raw.mockReset()
  signedIn.mockReset()
})

describe('useAccountForm', () => {
  it('signs in: posts to the editor server and tells useAuth', async () => {
    answer(200, { user: { sub: 'p1', name: maja.name } })
    const form = accounts.useAccountForm()
    const a = await form.submit('sign-in', { email: maja.email, password: 'pw' })
    expect(raw).toHaveBeenCalledWith('/auth/account/sign-in', {
      method: 'POST',
      body: { email: maja.email, password: 'pw' },
      ignoreResponseError: true,
    })
    expect(a?.user).toEqual({ sub: 'p1', name: maja.name })
    expect(signedIn).toHaveBeenCalledWith({ sub: 'p1', name: maja.name })
    expect(form.error.value).toBe('')
    expect(form.busy.value).toBe(false)
  })

  it('turns a refusal into a sentence, under its field when it names one', async () => {
    answer(400, { error: 'at least 12 characters', code: 'invalid', field: 'password' })
    const form = accounts.useAccountForm()
    const a = await form.submit('sign-up', {})
    expect(a).toMatchObject({ ok: false, code: 'invalid', field: 'password' })
    expect(form.fieldError('password')).toBe('Use a password of at least 12 characters.')
    expect(form.fieldError('email')).toBe('')
    expect(form.formError.value).toBe('')
    expect(signedIn).not.toHaveBeenCalled()
  })

  it('reads Retry-After on a 429', async () => {
    answer(429, { code: 'throttled' }, { 'retry-after': '120' })
    const form = accounts.useAccountForm()
    expect(await form.submit('sign-in', {})).toMatchObject({ retryAfter: 120 })
    expect(form.formError.value).toBe('Too many attempts. Try again in 2 min.')
  })

  it('says the service could not be reached when its own server cannot be', async () => {
    raw.mockRejectedValue(new Error('offline'))
    const form = accounts.useAccountForm()
    expect(await form.submit('sign-in', {})).toBeNull()
    expect(form.error.value).toBe('We could not reach Resotone. Try again in a moment.')
    expect(form.busy.value).toBe(false)
  })

  it('reads an answer with no body as empty', async () => {
    raw.mockResolvedValue({ ok: true, status: 204, _data: undefined, headers: new Headers() })
    expect(await accounts.useAccountForm().submit('forgot-password', {})).toMatchObject({ ok: true, data: {} })
  })
})

describe('loadConfig', () => {
  it('reads the options once, and is null when the server cannot say', async () => {
    const fetch = globalThis.$fetch as unknown as ReturnType<typeof vi.fn>
    fetch.mockResolvedValueOnce({ accounts: true })
    const { loadConfig } = accounts.useAccounts()
    expect(await loadConfig()).toEqual({ accounts: true })
    expect(await loadConfig()).toEqual({ accounts: true })
    expect(fetch).toHaveBeenCalledTimes(1)
    states.clear()
    fetch.mockRejectedValueOnce(new Error('404'))
    expect(await accounts.useAccounts().loadConfig()).toBeNull()
  })
})
