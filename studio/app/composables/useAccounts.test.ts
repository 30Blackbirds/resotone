// The parts of the account screens that decide something: what a refusal
// says, where to go after signing in, and how a mailed link's token is read.
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { da } from '~/i18n/da'

vi.stubGlobal('useRuntimeConfig', () => ({ public: {} }))
const { translate } = await import('./useT')
const { nextPath, refusalText, takeLinkToken } = await import('./useAccounts')
const en = (key: string, params?: Record<string, string | number>) => translate('en', key, params)

describe('refusalText', () => {
  it.each([
    ['credentials', 'Wrong email or password.'],
    ['link_invalid', 'This link is not valid. Check that you opened the whole link from the email.'],
    ['link_expired', 'This link has expired or was already used. Ask for a new one.'],
    ['link_used', 'This link was already used. Sign in with the password you chose.'],
    ['email_taken', 'This address cannot be used.'],
    ['current_password', 'Your current password is wrong.'],
    ['sign_up_closed', 'This installation does not let people create accounts. Ask an administrator to invite you.'],
    ['no_mail', 'This installation cannot send email.'],
    ['account_disabled', 'Your account is disabled in every organisation you belong to. Ask one of their owners or admins to enable it.'],
    ['password_common', 'Too many people use this password, so it is easy to guess. Choose another.'],
    ['provider_account', 'Your account is managed by your sign-in provider. Change it there.'],
  ])('words %s for a person', (code, text) => {
    expect(refusalText(en, { status: 400, code })).toBe(text)
  })

  it('rounds Retry-After up to whole minutes, at least one', () => {
    expect(refusalText(en, { status: 429, code: 'throttled', retryAfter: 61 })).toBe('Too many attempts. Try again in 2 min.')
    expect(refusalText(en, { status: 429, code: 'throttled', retryAfter: 1 })).toBe('Too many attempts. Try again in 1 min.')
    expect(refusalText(en, { status: 429, code: 'throttled' })).toBe('Too many attempts. Try again in 1 min.')
  })

  it('names the field that is wrong, with the installation\'s password length', () => {
    expect(refusalText(en, { status: 400, code: 'invalid', field: 'password' }, 16)).toBe('Use a password of at least 16 characters.')
    expect(refusalText(en, { status: 400, code: 'invalid', field: 'email' })).toBe('Enter one email address.')
    expect(refusalText(en, { status: 400, code: 'invalid', field: 'name' })).toBe('Enter a name of 1 to 100 characters.')
    expect(refusalText(en, { status: 400, code: 'invalid' })).toBe('Something in the form is not right. Check it and try again.')
  })

  it('tells an unreachable service from any other failure', () => {
    expect(refusalText(en, { status: 502 })).toBe('We could not reach Resotone. Try again in a moment.')
    expect(refusalText(en, { status: 503 })).toBe('We could not reach Resotone. Try again in a moment.')
    expect(refusalText(en, { status: 500, code: 'something_new' })).toBe(
      'Something went wrong. Try again, and let us know if it keeps happening.',
    )
  })

  it('has Danish for what it says', () => {
    const daT = (key: string, params?: Record<string, string | number>) => translate('da', key, params)
    expect(refusalText(daT, { status: 401, code: 'credentials' })).toBe(da['Wrong email or password.'])
  })
})

describe('nextPath', () => {
  it.each([
    ['/content', '/content'],
    ['/content?x=1', '/content?x=1'],
    ['//evil.example/x', '/'],
    ['https://evil.example', '/'],
    [undefined, '/'],
    [['/a'], '/'],
  ])('reads %s as %s', (given, want) => {
    expect(nextPath(given)).toBe(want)
  })
})

describe('takeLinkToken', () => {
  const token = 'a'.repeat(43)
  beforeEach(() => history.replaceState(null, '', '/confirm'))

  it('reads the token and clears it from the address bar', () => {
    history.replaceState(null, '', `/confirm?x=1#${token}`)
    expect(takeLinkToken()).toBe(token)
    expect(window.location.hash).toBe('')
    expect(window.location.pathname + window.location.search).toBe('/confirm?x=1')
  })

  it('is empty without a fragment, or with one that is not a token', () => {
    expect(takeLinkToken()).toBe('')
    history.replaceState(null, '', '/confirm#<script>')
    expect(takeLinkToken()).toBe('')
    expect(window.location.hash).toBe('')
  })
})
