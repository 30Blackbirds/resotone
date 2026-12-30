// The sign-in server's rules, without a provider or an API: the real login
// against a real provider is scripts/quickstart_smoke.sh. These pin what that run cannot provoke:
// half a configuration, an open redirect, a reused login, a token over the cookie
// budget, a header slipping through the proxy.
//
// Nitro's auto-imports do not exist under vitest, so each one is a global here,
// backed by a small fake event. The modules under test are the real ones.
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { EventEmitter } from 'node:events'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import type { Readable } from 'node:stream'
import { afterAll, afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { exportJWK, generateKeyPair, SignJWT } from 'jose'
import { person } from '../test/fake'

const [ada, bo, other, mallory, maja] = [0, 1, 2, 3, 4].map(person)

const client = vi.hoisted(() => ({
  discovery: vi.fn(),
  allowInsecureRequests: Symbol('allowInsecureRequests'),
  randomPKCECodeVerifier: vi.fn(() => 'the-verifier'),
  randomState: vi.fn(() => 'the-state'),
  randomNonce: vi.fn(() => 'the-nonce'),
  calculatePKCECodeChallenge: vi.fn(async () => 'the-challenge'),
  buildAuthorizationUrl: vi.fn(() => new URL('https://idp.example/authorize')),
  authorizationCodeGrant: vi.fn(),
  refreshTokenGrant: vi.fn(),
  fetchUserInfo: vi.fn(),
  skipSubjectCheck: Symbol('skipSubjectCheck'),
}))
vi.mock('openid-client', () => client)

interface FakeEvent {
  method: string
  path: string
  query: Record<string, string>
  headers: Record<string, string>
  body?: Uint8Array
  sessions: Record<string, Record<string, unknown>>
  response: { status?: number; headers: Record<string, string> }
}

function fakeEvent(over: Partial<FakeEvent> = {}): FakeEvent {
  return { method: 'GET', path: '', query: {}, headers: {}, sessions: {}, response: { headers: {} }, ...over }
}

class HttpError extends Error {
  constructor(public statusCode: number, message?: string) {
    super(message)
  }
}

const settings = {
  issuer: 'https://idp.example',
  clientId: 'resotone-editor',
  clientSecret: 'client-secret',
  clientSecretFile: '',
  scopes: '',
  editorUrl: 'https://cms.example/',
  apiUrl: 'http://api:3000/',
  sessionSecret: 'x'.repeat(32),
  sessionSecretFile: '',
  allowInsecure: '',
  requireProviderLogout: '',
  resource: '',
  secondStepParams: '',
  signInEndsClaim: '',
}
let runtime: Record<string, unknown>
let editorRuntime: Record<string, unknown>
let sealedLength: number

function session(event: FakeEvent, cfg: { name: string }) {
  event.sessions[cfg.name] ??= {}
  return {
    get data() {
      return event.sessions[cfg.name]
    },
    update: async (patch: Record<string, unknown>) => {
      Object.assign(event.sessions[cfg.name], patch)
    },
    clear: async () => {
      event.sessions[cfg.name] = {}
    },
  }
}

const redirects = (v: unknown) => (v as { redirect: string }).redirect

vi.stubGlobal('useRuntimeConfig', () => ({ oidc: runtime, editor: editorRuntime }))
vi.stubGlobal('createError', (e: { statusCode: number; statusMessage?: string }) => new HttpError(e.statusCode, e.statusMessage))
vi.stubGlobal('useSession', async (event: FakeEvent, cfg: { name: string }) => session(event, cfg))
vi.stubGlobal('sealSession', async () => 'x'.repeat(sealedLength))
vi.stubGlobal('getRequestHeader', (event: FakeEvent, h: string) => event.headers[h])
vi.stubGlobal('defineEventHandler', (fn: unknown) => fn)
vi.stubGlobal('getQuery', (event: FakeEvent) => event.query)
vi.stubGlobal('sendRedirect', (_: FakeEvent, url: string) => ({ redirect: url }))
vi.stubGlobal('getRequestURL', (event: FakeEvent) => new URL(`http://internal-host/${event.path}`))
vi.stubGlobal('getRouterParam', (event: FakeEvent) => event.path.split('?')[0])
vi.stubGlobal('readRawBody', async (event: FakeEvent) => event.body)
vi.stubGlobal('readBody', async (event: FakeEvent) => JSON.parse(new TextDecoder().decode(event.body)))
vi.stubGlobal('getRequestIP', () => '10.0.0.5')
vi.stubGlobal('setResponseStatus', (event: FakeEvent, status: number) => {
  event.response.status = status
})
vi.stubGlobal('setResponseHeader', (event: FakeEvent, k: string, v: string) => {
  event.response.headers[k] = v
})

const oidc = await import('./utils/oidc')
for (const [name, fn] of Object.entries(oidc)) vi.stubGlobal(name, fn)
const telemetry = await import('./utils/telemetry')
for (const [name, fn] of Object.entries(telemetry)) vi.stubGlobal(name, fn)
const accounts = await import('./utils/accounts')
for (const [name, fn] of Object.entries(accounts)) vi.stubGlobal(name, fn)
const login = (await import('./routes/auth/login.get')).default as unknown as (e: FakeEvent) => Promise<unknown>
const callback = (await import('./routes/auth/callback.get')).default as unknown as (e: FakeEvent) => Promise<unknown>
const me = (await import('./routes/auth/me.get')).default as unknown as (e: FakeEvent) => Promise<unknown>
const logout = (await import('./routes/auth/logout.post')).default as unknown as (e: FakeEvent) => Promise<unknown>
const proxy = (await import('./routes/proxy/[...path]')).default as unknown as (e: FakeEvent) => Promise<Uint8Array>
type Handler = (e: FakeEvent) => Promise<unknown>
const accountAction = (await import('./routes/auth/account/[action].post')).default as unknown as Handler
const accountConfig = (await import('./routes/auth/account/config.get')).default as unknown as Handler
const theme = (await import('./routes/auth/theme.get')).default as unknown as Handler
const invitation = (await import('./routes/auth/invitation/[token].get')).default as unknown as Handler
const decline = (await import('./routes/auth/invitation/[token]/decline.post')).default as unknown as Handler

const s = () => oidc.oidcSettings()!

function tokens(over: Record<string, unknown> = {}) {
  return {
    access_token: 'the-access-token',
    refresh_token: 'the-refresh-token',
    id_token: 'the-id-token',
    expiresIn: () => 3600,
    claims: () => ({ sub: 'user-1', email: ada.email, name: ada.name }),
    ...over,
  }
}

beforeEach(() => {
  runtime = { ...settings }
  editorRuntime = {}
  sealedLength = 100
  vi.clearAllMocks()
  // A new issuer per test defeats the per-process discovery cache.
  runtime.issuer = `https://idp.example/${Math.random()}`
  const { issuer } = runtime
  client.discovery.mockResolvedValue({
    serverMetadata: () => ({ issuer, jwks_uri: `${issuer}/jwks`, userinfo_endpoint: `${issuer}/userinfo` }),
  })
})

// Real keys, so the signature check is exercised rather than mocked.
const makeKey = async () => {
  const { privateKey, publicKey } = await generateKeyPair('ES256')
  return { privateKey, jwk: await exportJWK(publicKey) }
}
const trusted = await makeKey()
const forger = await makeKey()

async function idToken(over: Record<string, unknown> = {}, key = trusted.privateKey, alg = 'ES256') {
  const claims = { sub: 'user-1', email: ada.email, name: ada.name, nonce: 'n', ...over }
  return new SignJWT(claims)
    .setProtectedHeader({ alg, kid: 'k1' })
    .setIssuer(String(runtime.issuer))
    .setAudience('resotone-editor')
    .setIssuedAt()
    .setExpirationTime('5m')
    .sign(key)
}

describe('oidcSettings', () => {
  it('is null without an issuer: that is dev mode', () => {
    runtime.issuer = ''
    expect(oidc.oidcSettings()).toBeNull()
  })

  it.each(['clientId', 'clientSecret', 'editorUrl', 'apiUrl', 'sessionSecret'])(
    'refuses an issuer without %s rather than falling back to dev mode',
    (key) => {
      runtime[key] = ''
      expect(() => oidc.oidcSettings()).toThrow(key)
    },
  )

  it('refuses a session secret under 32 characters', () => {
    runtime.sessionSecret = 'x'.repeat(31)
    expect(() => oidc.oidcSettings()).toThrow('at least 32')
  })

  it('accepts a session secret of exactly 32 characters', () => {
    expect(s().sessionSecret).toHaveLength(32)
  })

  it('reads the waiver as exactly 1, including the number Nuxt parses it into', () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    runtime.allowInsecure = 1
    expect(s().allowInsecure).toBe(true)
    runtime.allowInsecure = '1'
    expect(s().allowInsecure).toBe(true)
    // Loud, but once per process, not once per request.
    expect(warn).toHaveBeenCalledTimes(1)
    expect(warn.mock.calls[0][0]).toContain('NUXT_OIDC_ALLOW_INSECURE=1')
    warn.mockRestore()
  })

  it.each(['true', 'yes', '0', '', 2])('does not read %s as the waiver', (v) => {
    runtime.allowInsecure = v
    expect(s().allowInsecure).toBe(false)
  })

  it.each([[1, true], ['1', true], ['true', false], ['', false], [0, false]])(
    'reads requireProviderLogout %s as %s',
    (v, want) => {
      runtime.requireProviderLogout = v
      expect(s().requireProviderLogout).toBe(want)
    },
  )

  it('strips a trailing slash, so the redirect URI has one form', () => {
    expect(oidc.redirectUri(s())).toBe('https://cms.example/auth/callback')
    expect(s().apiUrl).toBe('http://api:3000')
  })

  it('defaults the scopes when none are configured', () => {
    expect(s().scopes).toBe('openid profile email')
  })
})

describe('sessionConfig', () => {
  it('is HttpOnly and Strict, and Secure on https', () => {
    const { cookie } = oidc.sessionConfig(s())
    expect(cookie).toMatchObject({ httpOnly: true, sameSite: 'strict', secure: true })
  })

  it('is not Secure on a plain-http editor, or the browser would drop it', () => {
    runtime.editorUrl = 'http://localhost:8080'
    expect(oidc.sessionConfig(s()).cookie.secure).toBe(false)
  })
})

describe('oidcConfig', () => {
  it('only allows plain http when waived', async () => {
    await oidc.oidcConfig(s())
    expect(client.discovery.mock.calls[0][4]).toEqual({ timeout: 10 })

    runtime.issuer = 'http://idp.local/other'
    runtime.allowInsecure = '1'
    await oidc.oidcConfig(s())
    expect(client.discovery.mock.calls[1][4]).toEqual({ timeout: 10, execute: [client.allowInsecureRequests] })
  })

  it('caches a success and not a failure, so the editor recovers', async () => {
    client.discovery.mockRejectedValueOnce(new Error('provider down'))
    await expect(oidc.oidcConfig(s())).rejects.toThrow('provider down')
    await oidc.oidcConfig(s())
    await oidc.oidcConfig(s())
    expect(client.discovery).toHaveBeenCalledTimes(2)
  })

  // US-R382 AC-4: what the provider changes arrives without a restart, and a
  // provider that is down for a while changes nothing.
  it('reads the document again after an hour, and keeps the last one while it cannot', async () => {
    vi.useFakeTimers()
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {})
    try {
      const [first, second] = [{ n: 1 }, { n: 2 }]
      client.discovery.mockResolvedValueOnce(first).mockRejectedValueOnce(new Error('provider down')).mockResolvedValueOnce(second)
      expect(await oidc.oidcConfig(s())).toBe(first)
      await vi.advanceTimersByTimeAsync(59 * 60_000)
      expect(await oidc.oidcConfig(s())).toBe(first)
      expect(client.discovery).toHaveBeenCalledTimes(1)

      await vi.advanceTimersByTimeAsync(60_000)
      expect(await oidc.oidcConfig(s())).toBe(first)
      await vi.advanceTimersByTimeAsync(0)
      expect(await oidc.oidcConfig(s())).toBe(first)
      expect(client.discovery).toHaveBeenCalledTimes(2)
      expect(warn.mock.calls[0][0]).toContain('provider down')

      await vi.advanceTimersByTimeAsync(60_000)
      await oidc.oidcConfig(s())
      await vi.advanceTimersByTimeAsync(0)
      expect(await oidc.oidcConfig(s())).toBe(second)
      expect(client.discovery).toHaveBeenCalledTimes(3)
    } finally {
      warn.mockRestore()
      vi.useRealTimers()
    }
  })
})

// US-R382 AC-4: the document is read when the server starts, which
// goes on whatever comes of it.
describe('startSingleSignOn', () => {
  const said = () => {
    const lines: string[] = []
    const spies = (['info', 'warn'] as const).map((k) =>
      vi.spyOn(console, k).mockImplementation((m: string) => void lines.push(`${k}: ${m}`)),
    )
    return { lines, restore: () => spies.forEach((x) => x.mockRestore()) }
  }

  it('reads the document, so the first sign-in does not', async () => {
    const log = said()
    await oidc.startSingleSignOn()
    await oidc.oidcConfig(s())
    log.restore()
    expect(client.discovery).toHaveBeenCalledTimes(1)
    expect(log.lines).toEqual([`info: single sign-on: ready, with ${runtime.issuer}`])
  })

  it('says so and goes on when the provider is down or the settings are wrong', async () => {
    client.discovery.mockRejectedValueOnce(new Error('provider down'))
    const log = said()
    await oidc.startSingleSignOn()
    runtime.clientId = ''
    await oidc.startSingleSignOn()
    log.restore()
    expect(log.lines).toHaveLength(2)
    expect(log.lines[0]).toContain('provider down')
    expect(log.lines[1]).toContain('clientId')
    expect(log.lines.join()).not.toContain(settings.clientSecret)
  })

  it('does nothing without single sign-on', async () => {
    runtime.issuer = ''
    const log = said()
    await oidc.startSingleSignOn()
    log.restore()
    expect(log.lines).toEqual([])
    expect(client.discovery).not.toHaveBeenCalled()
  })
})

// US-R387 AC-4: every secret can come from a file.
describe('secrets from files', () => {
  const dir = mkdtempSync(join(tmpdir(), 'studio-secrets-'))
  afterAll(() => rmSync(dir, { recursive: true }))
  const file = (name: string, content: string) => {
    const path = join(dir, name)
    writeFileSync(path, content)
    return path
  }

  it('reads each one, without its last line break', () => {
    Object.assign(runtime, { clientSecret: '', clientSecretFile: file('client', 'from a file\n') })
    Object.assign(runtime, { sessionSecret: '', sessionSecretFile: file('old', `${'o'.repeat(40)}\r\n`) })
    expect(s()).toMatchObject({ clientSecret: 'from a file', sessionSecret: 'o'.repeat(40) })
    editorRuntime = { sessionSecretFile: file('session', `${'n'.repeat(40)}\n`) }
    expect(s().sessionSecret).toBe('n'.repeat(40))
  })

  it('reads a file once: a new secret takes a restart', () => {
    const path = file('once', 'first')
    Object.assign(runtime, { clientSecret: '', clientSecretFile: path })
    expect(s().clientSecret).toBe('first')
    writeFileSync(path, 'second')
    expect(s().clientSecret).toBe('first')
  })

  it.each([
    ['both are set', () => file('both', 'x'), 'client-secret', 'not both'],
    ['the file is empty', () => file('empty', '\n'), '', 'the file is empty'],
    ['the file is not there', () => join(dir, 'missing'), '', 'cannot read the file'],
  ])('refuses to work when %s, and names the setting only', (_, path, clientSecret, why) => {
    Object.assign(runtime, { clientSecret, clientSecretFile: path() })
    expect(() => s()).toThrow(`NUXT_OIDC_CLIENT_SECRET_FILE: `)
    expect(() => s()).toThrow(why)
    expect(() => s()).not.toThrow('client-secret')
  })
})

describe('assertSameOrigin', () => {
  const check = (e: FakeEvent) => oidc.assertSameOrigin(e as never, s())

  it.each(['GET', 'HEAD'])('lets %s through', (method) => {
    expect(() => check(fakeEvent({ method }))).not.toThrow()
  })

  it('accepts a write from the editor origin', () => {
    expect(() => check(fakeEvent({ method: 'POST', headers: { origin: 'https://cms.example' } }))).not.toThrow()
  })

  it('accepts a write the browser marks same-origin', () => {
    expect(() => check(fakeEvent({ method: 'POST', headers: { 'sec-fetch-site': 'same-origin' } }))).not.toThrow()
  })

  it.each(['https://evil.example', 'https://cms.example.evil.example', 'http://cms.example', 'null'])(
    'refuses a write from %s',
    (origin) => {
      expect(() => check(fakeEvent({ method: 'POST', headers: { origin } }))).toThrow('cross-origin')
    },
  )

  it('lets a foreign Origin win over a same-origin Sec-Fetch-Site', () => {
    const headers = { origin: 'https://evil.example', 'sec-fetch-site': 'same-origin' }
    expect(() => check(fakeEvent({ method: 'POST', headers }))).toThrow('cross-origin')
  })

  it('fails closed when the browser sends neither header', () => {
    expect(() => check(fakeEvent({ method: 'POST' }))).toThrow('cross-origin')
  })
})

describe('saveTokens', () => {
  it('refuses tokens over the cookie budget and leaves no session', async () => {
    const event = fakeEvent()
    sealedLength = 3801
    await expect(oidc.saveTokens(event as never, s(), tokens() as never)).rejects.toThrow('cookie budget')
    expect(event.sessions.resonans_session).toEqual({})
  })

  it('accepts tokens at exactly the budget', async () => {
    const event = fakeEvent()
    sealedLength = 3800
    await oidc.saveTokens(event as never, s(), tokens() as never)
    expect(event.sessions.resonans_session.accessToken).toBe('the-access-token')
  })

  it('keeps the old refresh token when a refresh response omits it', async () => {
    const event = fakeEvent({ sessions: { resonans_session: { refreshToken: 'old' } } })
    await oidc.saveTokens(event as never, s(), tokens({ refresh_token: undefined }) as never)
    expect(event.sessions.resonans_session.refreshToken).toBe('old')
  })

  // The ID token is the hint for logout. A refresh response may carry none, and
  // logout after the first refresh must still work.
  it('keeps the ID token when a refresh response omits it', async () => {
    const event = fakeEvent({ sessions: { resonans_session: { idToken: 'from-login' } } })
    await oidc.saveTokens(event as never, s(), tokens({ id_token: undefined }) as never)
    expect(event.sessions.resonans_session.idToken).toBe('from-login')
  })
})

describe('accessToken', () => {
  const now = () => Math.floor(Date.now() / 1000)
  const withSession = (data: Record<string, unknown>) => fakeEvent({ sessions: { resonans_session: data } })
  const get = (e: FakeEvent) => oidc.accessToken(e as never, s())

  it('is null with no session', async () => {
    expect(await get(fakeEvent())).toBeNull()
  })

  it('returns a token that is not near expiry, without refreshing', async () => {
    expect(await get(withSession({ accessToken: 'at', refreshToken: 'rt', expiresAt: now() + 60 }))).toBe('at')
    expect(client.refreshTokenGrant).not.toHaveBeenCalled()
  })

  it('refreshes within 30 seconds of expiry', async () => {
    client.refreshTokenGrant.mockResolvedValue(tokens({ access_token: 'fresh' }))
    expect(await get(withSession({ accessToken: 'at', refreshToken: 'rt', expiresAt: now() + 10 }))).toBe('fresh')
  })

  it('clears the session when it expired with no refresh token', async () => {
    const event = withSession({ accessToken: 'at', expiresAt: now() - 1 })
    expect(await get(event)).toBeNull()
    expect(event.sessions.resonans_session).toEqual({})
  })

  it('clears the session when the provider refuses the refresh', async () => {
    client.refreshTokenGrant.mockRejectedValue(new Error('invalid_grant'))
    const event = withSession({ accessToken: 'at', refreshToken: 'rt', expiresAt: now() - 1 })
    expect(await get(event)).toBeNull()
    expect(event.sessions.resonans_session).toEqual({})
  })
})

describe('GET /auth/login', () => {
  const nextAfter = async (next?: string) => {
    const event = fakeEvent({ query: next === undefined ? {} : { next } })
    await login(event)
    return event.sessions.resonans_login.next
  }

  it('stores the transaction and sends PKCE, state and nonce', async () => {
    const event = fakeEvent()
    expect(redirects(await login(event))).toBe('https://idp.example/authorize')
    expect(event.sessions.resonans_login).toMatchObject({ verifier: 'the-verifier', state: 'the-state', nonce: 'the-nonce' })
    expect(client.buildAuthorizationUrl.mock.calls[0][1]).toMatchObject({
      code_challenge: 'the-challenge',
      code_challenge_method: 'S256',
      state: 'the-state',
      nonce: 'the-nonce',
      redirect_uri: 'https://cms.example/auth/callback',
    })
  })

  it('never sends the verifier to the provider', async () => {
    await login(fakeEvent())
    expect(JSON.stringify(client.buildAuthorizationUrl.mock.calls[0][1])).not.toContain('the-verifier')
  })

  it('sends a resource only when configured', async () => {
    await login(fakeEvent())
    expect(client.buildAuthorizationUrl.mock.calls[0][1]).not.toHaveProperty('resource')
    runtime.resource = 'https://cms.example/api'
    await login(fakeEvent())
    expect(client.buildAuthorizationUrl.mock.calls[1][1]).toHaveProperty('resource', 'https://cms.example/api')
  })

  // What matters is where a browser lands, so every cell resolves the stored
  // destination as a browser resolves a Location header (WHATWG URL, which Node
  // shares) and asserts the origin.
  const lands = (location: string) => new URL(location, 'https://cms.example')

  it.each([
    ['protocol-relative', '//evil.example'],
    ['absolute, other host', 'https://evil.example/x'],
    ['absolute, same host other port', 'https://cms.example:8443/x'],
    ['backslash', '/\\evil.example'],
    ['slash backslash', '/\\/evil.example'],
    ['tab', '/\t/evil.example'],
    ['leading tab', '\t//evil.example'],
    ['newline', '/\n/evil.example'],
    ['carriage return', '/\r/evil.example'],
    ['javascript:', 'javascript:alert(1)'],
    // Same origin after resolving, but the path is //evil.example, which a
    // browser reads as a host. Only the `//` rule stops it.
    ['dot segment to a double slash', '/.//evil.example'],
    ['empty', ''],
  ])('%s: replaced by the start page', async (_, next) => {
    const stored = await nextAfter(next)
    expect(stored).toBe('/')
    expect(lands(stored).origin).toBe('https://cms.example')
  })

  // Encoded forms stay encoded: they are paths on this editor, not hosts.
  it.each([
    ['encoded tab', '/%09/evil.example'],
    ['encoded slashes', '/%2F%2Fevil.example'],
    ['encoded backslash', '/%5Cevil.example'],
    ['no leading slash', 'evil.example'],
  ])('%s: stays on this editor', async (_, next) => {
    const stored = await nextAfter(next)
    expect(stored.startsWith('//')).toBe(false)
    expect(lands(stored).origin).toBe('https://cms.example')
  })

  // The control that shows the cells above can see a difference: a real path
  // comes back, so they do not pass because everything becomes '/'.
  it.each([
    ['the start page', '/', '/'],
    ['a path', '/content/post', '/content/post'],
    ['a path with query and fragment', '/content?type=post#latest', '/content?type=post#latest'],
    ['this editor as an absolute URL', 'https://cms.example/content', '/content'],
  ])('POSITIVE CONTROL: %s is kept', async (_, next, want) => {
    expect(await nextAfter(next)).toBe(want)
  })

  // US-R382 AC-4.
  it('goes back to the sign-in screen, which says why, when the provider is down', async () => {
    client.discovery.mockRejectedValueOnce(new Error('provider down'))
    const event = fakeEvent({ query: { next: '/content/page?x=1' } })
    expect(redirects(await login(event))).toBe('/login?reason=provider&next=%2Fcontent%2Fpage%3Fx%3D1')
    expect(event.sessions.resonans_login).toBeUndefined()
    client.discovery.mockRejectedValueOnce(new Error('provider down'))
    expect(redirects(await login(fakeEvent({ query: { next: 'https://evil.example/' } })))).toBe('/login?reason=provider&next=%2F')
    // The next try works once the provider is back.
    expect(redirects(await login(fakeEvent()))).toBe('https://idp.example/authorize')
  })

  it('is a 404 in dev mode', async () => {
    runtime.issuer = ''
    await expect(login(fakeEvent())).rejects.toMatchObject({ statusCode: 404 })
  })

  it('asks the provider to let the user choose again only on switch=1', async () => {
    await login(fakeEvent())
    expect(client.buildAuthorizationUrl.mock.calls[0][1]).not.toHaveProperty('prompt')
    await login(fakeEvent({ query: { switch: '1' } }))
    expect(client.buildAuthorizationUrl.mock.calls[1][1]).toHaveProperty('prompt', 'select_account')
    await login(fakeEvent({ query: { switch: 'yes' } }))
    expect(client.buildAuthorizationUrl.mock.calls[2][1]).not.toHaveProperty('prompt')
  })

  it('keeps the destination check when switching', async () => {
    const event = fakeEvent({ query: { switch: '1', next: '//evil.example' } })
    await login(event)
    expect(event.sessions.resonans_login.next).toBe('/')
  })
})

describe('GET /auth/callback', () => {
  let before: typeof fetch
  beforeEach(() => {
    before = globalThis.fetch
    // The provider's published keys: only the trusted key, never the forger's.
    vi.stubGlobal('fetch', async () => Response.json({ keys: [{ ...trusted.jwk, kid: 'k1', alg: 'ES256' }] }))
  })
  afterEach(() => {
    vi.stubGlobal('fetch', before)
  })
  const started = (over: Record<string, unknown> = {}) =>
    fakeEvent({
      path: 'auth/callback?code=abc&state=the-state',
      sessions: { resonans_login: { verifier: 'v', state: 'the-state', nonce: 'n', next: '/content', ...over } },
    })

  it('logs in and goes to the stored destination', async () => {
    const id_token = await idToken()
    client.authorizationCodeGrant.mockResolvedValue(tokens({ id_token }))
    const event = started()
    expect(redirects(await callback(event))).toBe('/content')
    expect(event.sessions.resonans_session).toMatchObject({
      accessToken: 'the-access-token',
      idToken: id_token,
      user: { sub: 'user-1', email: ada.email, name: ada.name },
    })
  })

  it('checks a stored destination again before redirecting to it', async () => {
    client.authorizationCodeGrant.mockResolvedValue(tokens({ id_token: await idToken() }))
    expect(redirects(await callback(started({ next: '/\t/evil.example' })))).toBe('/')
  })

  it('checks state, PKCE and nonce, and requires an ID token', async () => {
    client.authorizationCodeGrant.mockResolvedValue(tokens({ id_token: await idToken() }))
    await callback(started())
    expect(client.authorizationCodeGrant.mock.calls[0][2]).toEqual({
      pkceCodeVerifier: 'v',
      expectedState: 'the-state',
      expectedNonce: 'n',
      idTokenExpected: true,
    })
  })

  it('builds the current URL from configuration, not the Host header', async () => {
    client.authorizationCodeGrant.mockResolvedValue(tokens({ id_token: await idToken() }))
    await callback(started())
    expect(String(client.authorizationCodeGrant.mock.calls[0][1])).toBe(
      'https://cms.example/auth/callback?code=abc&state=the-state',
    )
  })

  it('spends the transaction, so a second callback starts over', async () => {
    client.authorizationCodeGrant.mockResolvedValue(tokens({ id_token: await idToken() }))
    const event = started()
    await callback(event)
    expect(event.sessions.resonans_login).toEqual({})
    await callback(event)
    expect(client.authorizationCodeGrant).toHaveBeenCalledTimes(1)
  })

  it('spends the transaction when the provider refuses too', async () => {
    client.authorizationCodeGrant.mockRejectedValue(new Error('invalid_grant'))
    const event = started()
    await callback(event)
    expect(event.sessions.resonans_login).toEqual({})
    expect(event.sessions.resonans_session ?? {}).toEqual({})
  })

  it.each(['verifier', 'state', 'nonce'])('does not call the provider without a stored %s', async (key) => {
    const event = started({ [key]: undefined })
    expect(redirects(await callback(event))).toMatch(/^\/login\?/)
    expect(client.authorizationCodeGrant).not.toHaveBeenCalled()
  })

  it('says the provider is down when it is, and spends the transaction', async () => {
    client.discovery.mockRejectedValueOnce(new Error('provider down'))
    const event = started()
    expect(redirects(await callback(event))).toBe('/login?reason=provider')
    expect(event.sessions.resonans_login).toEqual({})
    expect(client.authorizationCodeGrant).not.toHaveBeenCalled()
  })

  it('refuses when the grant fails', async () => {
    client.authorizationCodeGrant.mockRejectedValue(new Error('state mismatch'))
    expect(redirects(await callback(started()))).toMatch(/^\/login\?/)
  })

  const refused = async (id_token: string | undefined) => {
    client.authorizationCodeGrant.mockResolvedValue(tokens({ id_token }))
    const event = started()
    expect(redirects(await callback(event))).toBe('/login?reason=refused')
    expect(event.sessions.resonans_session ?? {}).toEqual({})
  }

  it('refuses an ID token without a subject and saves nothing', async () => refused(await idToken({ sub: '' })))

  it('refuses an ID token signed by a key the provider does not publish', async () => {
    await refused(await idToken({}, forger.privateKey))
  })

  it('accepts the same claims signed by the published key (control)', async () => {
    const event = started()
    client.authorizationCodeGrant.mockResolvedValue(tokens({ id_token: await idToken() }))
    expect(redirects(await callback(event))).toBe('/content')
  })

  it('refuses a token reply with no ID token', async () => refused(undefined))

  it('refuses an unsigned ID token', async () => {
    const b64 = (o: object) => Buffer.from(JSON.stringify(o)).toString('base64url')
    const claims = { sub: 'user-1', nonce: 'n', iss: runtime.issuer, aud: 'resotone-editor', exp: 9999999999 }
    await refused(`${b64({ alg: 'none' })}.${b64(claims)}.`)
  })

  it('refuses an ID token with the wrong nonce, audience or issuer', async () => {
    await refused(await idToken({ nonce: 'other' }))
    await refused(await new SignJWT({ sub: 'u', nonce: 'n' }).setProtectedHeader({ alg: 'ES256', kid: 'k1' })
      .setIssuer(String(runtime.issuer)).setAudience('someone-else').setExpirationTime('5m').sign(trusted.privateKey))
    await refused(await new SignJWT({ sub: 'u', nonce: 'n' }).setProtectedHeader({ alg: 'ES256', kid: 'k1' })
      .setIssuer('https://evil.example').setAudience('resotone-editor').setExpirationTime('5m').sign(trusted.privateKey))
  })

  it('refuses an expired ID token', async () => {
    await refused(await new SignJWT({ sub: 'u', nonce: 'n' }).setProtectedHeader({ alg: 'ES256', kid: 'k1' })
      .setIssuer(String(runtime.issuer)).setAudience('resotone-editor').setExpirationTime(Math.floor(Date.now() / 1000) - 3600)
      .sign(trusted.privateKey))
  })
})

// OIDC Core lets a provider send email and name in the ID token or only from
// UserInfo (5.4, 5.5). Either way the editor must know who logged in, and a
// UserInfo answer about someone else must never be believed (5.3.4).
describe('GET /auth/callback: profile claims', () => {
  let before: typeof fetch
  beforeEach(() => {
    before = globalThis.fetch
    vi.stubGlobal('fetch', async () => Response.json({ keys: [{ ...trusted.jwk, kid: 'k1', alg: 'ES256' }] }))
  })
  afterEach(() => {
    vi.stubGlobal('fetch', before)
  })
  const login = async (claims: Record<string, unknown>) => {
    client.authorizationCodeGrant.mockResolvedValue(tokens({ id_token: await idToken(claims) }))
    const event = fakeEvent({
      path: 'auth/callback?code=abc&state=the-state',
      sessions: { resonans_login: { verifier: 'v', state: 'the-state', nonce: 'n', next: '/content' } },
    })
    return { event, to: redirects(await callback(event)) }
  }

  it('takes email and name from the ID token and does not ask UserInfo', async () => {
    const { event, to } = await login({})
    expect(to).toBe('/content')
    expect(event.sessions.resonans_session.user).toEqual({ sub: 'user-1', email: ada.email, name: ada.name })
    expect(client.fetchUserInfo).not.toHaveBeenCalled()
  })

  it('fetches them from UserInfo with the access token when the ID token lacks them', async () => {
    client.fetchUserInfo.mockResolvedValue({ sub: 'user-1', email: bo.email, name: bo.name })
    const { event, to } = await login({ email: undefined, name: undefined })
    expect(to).toBe('/content')
    expect(event.sessions.resonans_session.user).toEqual({ sub: 'user-1', email: bo.email, name: bo.name })
    expect(client.fetchUserInfo.mock.calls[0][1]).toBe('the-access-token')
  })

  it('keeps what the ID token has and fills only the missing claim from UserInfo', async () => {
    client.fetchUserInfo.mockResolvedValue({ sub: 'user-1', email: other.email, name: bo.name })
    const { event } = await login({ name: undefined })
    expect(event.sessions.resonans_session.user).toEqual({ sub: 'user-1', email: ada.email, name: bo.name })
  })

  it('still logs in, shown by sub, when UserInfo fails', async () => {
    client.fetchUserInfo.mockRejectedValue(new Error('503'))
    const { event, to } = await login({ email: undefined, name: undefined })
    expect(to).toBe('/content')
    expect(event.sessions.resonans_session).toMatchObject({ accessToken: 'the-access-token', user: { sub: 'user-1' } })
    expect(event.sessions.resonans_session.user).toEqual({ sub: 'user-1', email: undefined, name: undefined })
  })

  it('does not ask UserInfo when the provider publishes no endpoint', async () => {
    const { issuer } = runtime
    client.discovery.mockResolvedValue({ serverMetadata: () => ({ issuer, jwks_uri: `${issuer}/jwks` }) })
    const { event, to } = await login({ email: undefined, name: undefined })
    expect(to).toBe('/content')
    expect(event.sessions.resonans_session.user).toEqual({ sub: 'user-1', email: undefined, name: undefined })
    expect(client.fetchUserInfo).not.toHaveBeenCalled()
  })

  it('refuses the login when UserInfo answers for another subject, and saves nothing', async () => {
    client.fetchUserInfo.mockResolvedValue({ sub: 'user-2', email: mallory.email, name: mallory.name })
    const { event, to } = await login({ email: undefined, name: undefined })
    expect(to).toBe('/login?reason=refused')
    expect(event.sessions.resonans_session ?? {}).toEqual({})
  })

  it('refuses the login when the UserInfo answer has no subject', async () => {
    client.fetchUserInfo.mockResolvedValue({ email: bo.email })
    const { to } = await login({ email: undefined, name: undefined })
    expect(to).toBe('/login?reason=refused')
  })
})

describe('GET /auth/me', () => {
  it('is 401 with no session', async () => {
    await expect(me(fakeEvent())).rejects.toMatchObject({ statusCode: 401 })
  })

  it('returns the user and never a token', async () => {
    const event = fakeEvent({ sessions: { resonans_session: { accessToken: 'at', user: { sub: 'u' } } } })
    const answer = await me(event)
    expect(answer).toEqual({ user: { sub: 'u' }, kind: 'sso', canSwitch: false, stepAsked: false })
    expect(JSON.stringify(answer)).not.toContain('at"')
  })

  const loggedIn = () => fakeEvent({ sessions: { resonans_session: { accessToken: 'at', user: { sub: 'u' } } } })
  const advertising = (prompts: unknown) => {
    const { issuer } = runtime
    client.discovery.mockResolvedValue({
      serverMetadata: () => ({ issuer, jwks_uri: `${issuer}/jwks`, prompt_values_supported: prompts }),
    })
  }

  it('offers the switch when the provider advertises prompt=select_account', async () => {
    advertising(['login', 'consent', 'select_account'])
    expect(await me(loggedIn())).toMatchObject({ canSwitch: true })
  })

  it('does not offer it when the provider does not advertise it', async () => {
    advertising(['login', 'consent'])
    expect(await me(loggedIn())).toMatchObject({ canSwitch: false })
  })

  it('answers without the switch when discovery fails', async () => {
    client.discovery.mockRejectedValue(new Error('down'))
    expect(await me(loggedIn())).toEqual({ user: { sub: 'u' }, kind: 'sso', canSwitch: false, stepAsked: false })
  })
})

describe('POST /auth/logout', () => {
  const after = 'https://cms.example/login'
  const loggedIn = { accessToken: 'at', idToken: 'the-id-token' }
  const post = (sessions = {}) =>
    fakeEvent({ method: 'POST', headers: { origin: 'https://cms.example' }, sessions })

  // The provider's end_session_endpoint, answered per test. The proxy's tests
  // below stub fetch as well, so the stub is put back after each one.
  const endSession = vi.fn()
  let fetchBefore: typeof fetch
  beforeEach(() => {
    fetchBefore = globalThis.fetch
    vi.stubGlobal('fetch', endSession)
    client.discovery.mockResolvedValue({ serverMetadata: () => ({ end_session_endpoint: 'https://idp.example/logout' }) })
  })
  afterEach(() => {
    vi.stubGlobal('fetch', fetchBefore)
  })
  const sent = () => new URLSearchParams(String(endSession.mock.calls[0][1].body))
  const answer = (status: number, body = '', headers: Record<string, string> = {}) =>
    endSession.mockResolvedValue(new Response(body, { status, headers }))

  it('refuses a cross-origin logout and keeps the session', async () => {
    const event = post({ resonans_session: { ...loggedIn } })
    event.headers.origin = 'https://evil.example'
    await expect(logout(event)).rejects.toMatchObject({ statusCode: 403 })
    expect(event.sessions.resonans_session.accessToken).toBe('at')
    expect(endSession).not.toHaveBeenCalled()
  })

  it('clears the session and goes to /login when the provider has no logout', async () => {
    client.discovery.mockResolvedValue({ serverMetadata: () => ({}) })
    const event = post({ resonans_session: { ...loggedIn } })
    expect(await logout(event)).toEqual({ redirect: '/login' })
    expect(event.sessions.resonans_session).toEqual({})
    expect(endSession).not.toHaveBeenCalled()
  })

  it('keeps the session, and says so, when the provider is down', async () => {
    client.discovery.mockRejectedValueOnce(new Error('provider down'))
    const event = post({ resonans_session: { ...loggedIn } })
    await expect(logout(event)).rejects.toMatchObject({ statusCode: 502 })
    expect(event.sessions.resonans_session.accessToken).toBe('at')
  })

  it('asks the provider nothing when nobody is logged in', async () => {
    expect(await logout(post())).toEqual({ redirect: '/login' })
    expect(endSession).not.toHaveBeenCalled()
  })

  // NUXT_OIDC_REQUIRE_PROVIDER_LOGOUT=1: a provider that must end the session
  // and advertises no way to do it is an error, not a local logout.
  it('with provider logout required and no end_session_endpoint: error, and still logged in', async () => {
    runtime.requireProviderLogout = '1'
    client.discovery.mockResolvedValue({ serverMetadata: () => ({}) })
    const event = post({ resonans_session: { ...loggedIn } })
    await expect(logout(event)).rejects.toMatchObject({
      statusCode: 502,
      message: 'the provider offers no logout; you are still logged in',
    })
    expect(event.sessions.resonans_session).toEqual(loggedIn)
    expect(endSession).not.toHaveBeenCalled()
  })

  it('with provider logout required and an end_session_endpoint: ends both, as without it', async () => {
    runtime.requireProviderLogout = '1'
    answer(302, '', { location: after })
    const event = post({ resonans_session: { ...loggedIn } })
    expect(await logout(event)).toEqual({ redirect: '/login' })
    expect(endSession).toHaveBeenCalledTimes(1)
    expect(event.sessions.resonans_session).toEqual({})
  })

  it('with provider logout required, still asks the provider nothing when nobody is logged in', async () => {
    runtime.requireProviderLogout = '1'
    client.discovery.mockResolvedValue({ serverMetadata: () => ({}) })
    expect(await logout(post())).toEqual({ redirect: '/login' })
    expect(endSession).not.toHaveBeenCalled()
  })

  // The success path: the provider ends its session for the hint, and only then
  // is the local one cleared.
  it.each([
    ['a 302 to the registered URI', () => answer(302, '', { location: after })],
    ['a 200 JSON naming the registered URI', () => answer(200, JSON.stringify({ redirect: true, url: after }), { 'content-type': 'application/json' })],
  ])('ends the session at the provider with the ID token as hint, then here (%s)', async (_, provider) => {
    provider()
    const event = post({ resonans_session: { ...loggedIn } })
    expect(await logout(event)).toEqual({ redirect: '/login' })
    expect(String(endSession.mock.calls[0][0])).toBe('https://idp.example/logout')
    expect(endSession.mock.calls[0][1]).toMatchObject({ method: 'POST', redirect: 'manual' })
    expect(Object.fromEntries(sent())).toEqual({
      id_token_hint: 'the-id-token',
      client_id: 'resotone-editor',
      post_logout_redirect_uri: after,
    })
    expect(event.sessions.resonans_session).toEqual({})
  })

  // Every other answer is a failure, and then nothing pretends: the provider's
  // session is alive, so the local one stays and the editor is told.
  it.each([
    ['the provider asks for confirmation', () => answer(400, 'User confirmation is required')],
    ['the provider cannot verify the hint', () => answer(400, '{"error":"invalid_token"}', { 'content-type': 'application/json' })],
    ['the provider answers with an HTML page', () => answer(200, '<html>Log out?</html>', { 'content-type': 'text/html' })],
    ['the provider redirects somewhere unregistered', () => answer(302, '', { location: 'https://evil.example/' })],
    ['the provider answers JSON naming somewhere unregistered', () => answer(200, JSON.stringify({ redirect: true, url: 'https://evil.example/' }), { 'content-type': 'application/json' })],
    ['the provider answers JSON without redirect: true', () => answer(200, JSON.stringify({ url: after }), { 'content-type': 'application/json' })],
    ['the connection drops', () => endSession.mockRejectedValue(new TypeError('fetch failed'))],
  ])('%s: error, and still logged in', async (_, provider) => {
    provider()
    const event = post({ resonans_session: { ...loggedIn } })
    await expect(logout(event)).rejects.toMatchObject({ statusCode: 502, message: expect.stringContaining('still logged in') })
    expect(event.sessions.resonans_session).toEqual(loggedIn)
  })

  // The exact text of the 502, with and without a response body to quote.
  it.each([
    ['with a body', () => answer(400, 'User confirmation is required'), 'the provider did not end the session (400: User confirmation is required); you are still logged in'],
    ['without a body', () => answer(302, '', { location: 'https://evil.example/' }), 'the provider did not end the session (302); you are still logged in'],
  ])('names the provider\'s answer in the error (%s)', async (_, provider, message) => {
    provider()
    await expect(logout(post({ resonans_session: { ...loggedIn } }))).rejects.toMatchObject({ statusCode: 502, message })
  })

  it('refuses when the session holds no ID token, and keeps it', async () => {
    // A session from before the ID token was kept.
    const event = post({ resonans_session: { accessToken: 'at' } })
    await expect(logout(event)).rejects.toMatchObject({ statusCode: 409, message: expect.stringContaining('still logged in') })
    expect(endSession).not.toHaveBeenCalled()
    expect(event.sessions.resonans_session).toEqual({ accessToken: 'at' })
  })
})

describe('/proxy', () => {
  const upstream = vi.fn()
  vi.stubGlobal('fetch', upstream)
  const loggedIn = { resonans_session: { accessToken: 'the-access-token' } }
  const call = (over: Partial<FakeEvent> = {}) =>
    proxy(fakeEvent({ path: 'api/v1/schema', sessions: loggedIn, ...over }))

  beforeEach(() => {
    upstream.mockImplementation(
      async () => new Response('{}', { status: 200, headers: { 'content-type': 'application/json' } }),
    )
  })

  it('adds the bearer on the server', async () => {
    await call()
    const [url, init] = upstream.mock.calls[0]
    expect(String(url)).toBe('http://api:3000/api/v1/schema')
    expect(init.headers.authorization).toBe('Bearer the-access-token')
  })

  it('is 401 without a session and calls nothing', async () => {
    await expect(call({ sessions: {} })).rejects.toMatchObject({ statusCode: 401 })
    expect(upstream).not.toHaveBeenCalled()
  })

  it('forwards the listed headers and nothing else', async () => {
    await call({
      headers: {
        accept: 'application/json',
        'if-match': '"v1"',
        cookie: 'resonans_session=sealed',
        authorization: 'Bearer from-the-browser',
        'x-dev-tenant': 'other-tenant',
        'x-scope-orgid': 'other-tenant',
      },
    })
    expect(upstream.mock.calls[0][1].headers).toEqual({
      authorization: 'Bearer the-access-token',
      accept: 'application/json',
      'if-match': '"v1"',
    })
  })

  it('does not return headers off the list', async () => {
    upstream.mockResolvedValue(
      new Response('{}', {
        status: 200,
        headers: { 'content-type': 'application/json', etag: '"v1"', 'retry-after': '5', 'set-cookie': 'a=b', 'x-internal': 'c' },
      }),
    )
    const event = fakeEvent({ path: 'api/v1/schema', sessions: loggedIn })
    await proxy(event)
    expect(Object.keys(event.response.headers).sort()).toEqual(['content-type', 'etag', 'retry-after'])
  })

  it.each([
    'delivery/v1/post',
    '_assets/a.png',
    'healthz',
    'api/v2/schema',
    'api/v1/../../delivery/v1/post',
    'api/v1/%2e%2e/x',
    'api/v1/%2E%2E/%2E%2E/delivery/v1/post',
    'api/v1/.%2e/x',
  ])('refuses the path %s', async (path) => {
    await expect(call({ path })).rejects.toMatchObject({ statusCode: 404 })
    expect(upstream).not.toHaveBeenCalled()
  })

  it('refuses a cross-origin write before it reads a token', async () => {
    await expect(call({ method: 'POST', headers: { origin: 'https://evil.example' } })).rejects.toMatchObject({
      statusCode: 403,
    })
    expect(upstream).not.toHaveBeenCalled()
  })

  it('passes the status and the body back', async () => {
    upstream.mockResolvedValue(new Response('nope', { status: 409 }))
    const event = fakeEvent({ path: 'api/v1/documents', sessions: loggedIn })
    const body = await proxy(event)
    expect(event.response.status).toBe(409)
    expect(new TextDecoder().decode(body)).toBe('nope')
  })

  it('takes the project of a link from its address, and of a call from its header only', async () => {
    await call({ path: 'api/v1/exports/1/download?project=p1' })
    expect(upstream.mock.calls[0][1].headers['x-resotone-project']).toBe('p1')
    await call({ path: 'api/v1/exports/1/download?project=p1', headers: { 'x-resotone-project': 'p2' } })
    expect(upstream.mock.calls[1][1].headers['x-resotone-project']).toBe('p2')
    await call({ path: 'api/v1/exports?project=p1', method: 'POST', headers: { origin: 'https://cms.example' } })
    expect(upstream.mock.calls[2][1].headers).not.toHaveProperty('x-resotone-project')
  })

  it('passes a file to save on as it comes, and stops when the browser does', async () => {
    let sent = 0
    let stopped = false
    const endless = new ReadableStream({
      pull(c) {
        sent++
        c.enqueue(new Uint8Array(1024))
      },
      cancel() {
        stopped = true
      },
    })
    upstream.mockResolvedValue(new Response(endless, { headers: { 'content-disposition': 'attachment; filename=a.zip', 'content-length': '9' } }))
    const res = new EventEmitter()
    const event = Object.assign(fakeEvent({ path: 'api/v1/exports/1/download', sessions: loggedIn }), { node: { res } })
    const file = (await proxy(event)) as unknown as Readable
    expect(event.response.headers['content-length']).toBe(9)
    for await (const chunk of file.iterator({ destroyOnReturn: false })) {
      expect(chunk.length).toBeGreaterThan(0)
      break
    }
    expect(sent).toBeLessThan(200)
    res.emit('close')
    await vi.waitFor(() => expect(stopped).toBe(true))
  })

  it('ends a file that breaks off as broken', async () => {
    const broken = new ReadableStream({ pull: (c) => c.error(new Error('gone')) })
    upstream.mockResolvedValue(new Response(broken, { headers: { 'content-disposition': 'attachment' } }))
    const res = Object.assign(new EventEmitter(), { destroy: vi.fn() })
    const file = (await proxy(Object.assign(fakeEvent({ path: 'api/v1/exports/1/download', sessions: loggedIn }), { node: { res } }))) as unknown as Readable
    file.resume()
    await vi.waitFor(() => expect(res.destroy).toHaveBeenCalled())
  })

  it('does not follow an upstream redirect with the token', async () => {
    await call()
    expect(upstream.mock.calls[0][1].redirect).toBe('manual')
  })

  it('sends a body on a write and none on a read', async () => {
    const bytes = new TextEncoder().encode('{"a":1}')
    await call({ method: 'POST', headers: { origin: 'https://cms.example' }, body: bytes })
    expect(new TextDecoder().decode(upstream.mock.calls[0][1].body)).toBe('{"a":1}')
    await call({ body: bytes })
    expect(upstream.mock.calls[1][1].body).toBeUndefined()
  })
})

// Resotone's own accounts, with no single sign-on: only the editor's settings.
describe('accounts only', () => {
  const api = vi.fn()
  let fetchBefore: typeof fetch
  beforeEach(() => {
    runtime = {}
    editorRuntime = { url: 'https://cms.example/', apiUrl: 'http://api:3000/', sessionSecret: 'y'.repeat(32) }
    fetchBefore = globalThis.fetch
    vi.stubGlobal('fetch', api)
    api.mockReset()
  })
  afterEach(() => {
    vi.stubGlobal('fetch', fetchBefore)
  })
  const json = (status: number, body: unknown, headers: Record<string, string> = {}) =>
    api.mockResolvedValue(new Response(body === null ? null : JSON.stringify(body), { status, headers: { 'content-type': 'application/json', ...headers } }))
  const signedIn = { token: 'rss_secret', expiresAt: '2030-01-01T00:00:00Z', person: { id: 'p1', name: maja.name, email: maja.email } }
  const post = (action: string, body: unknown, over: Partial<FakeEvent> = {}) =>
    accountAction(
      fakeEvent({
        method: 'POST',
        path: action,
        headers: { origin: 'https://cms.example', 'x-forwarded-for': '203.0.113.9' },
        body: new TextEncoder().encode(JSON.stringify(body)),
        ...over,
      }),
    )

  describe('editorSettings', () => {
    it('is on with the API address, and dev mode without one', () => {
      expect(oidc.editorSettings()).toEqual({ editorUrl: 'https://cms.example', apiUrl: 'http://api:3000', sessionSecret: 'y'.repeat(32) })
      editorRuntime = {}
      expect(oidc.editorSettings()).toBeNull()
    })

    it.each(['url', 'sessionSecret'])('refuses the API address without %s', (key) => {
      editorRuntime[key] = ''
      expect(() => oidc.editorSettings()).toThrow(key === 'url' ? 'editorUrl' : key)
    })

    it('refuses a short session secret', () => {
      editorRuntime.sessionSecret = 'short'
      expect(() => oidc.editorSettings()).toThrow('at least 32')
    })

    it('reads the earlier NUXT_OIDC_ names when the new ones are not set', () => {
      editorRuntime = {}
      runtime = { apiUrl: 'http://api:3000', editorUrl: 'https://cms.example', sessionSecret: 'z'.repeat(32) }
      expect(oidc.editorSettings()?.sessionSecret).toBe('z'.repeat(32))
    })

    it('is the single sign-on settings when an issuer is set', () => {
      runtime = { ...settings }
      expect(oidc.editorSettings()).toMatchObject({ issuer: 'https://idp.example', apiUrl: 'http://api:3000' })
    })
  })

  it('signs in: the token goes into the cookie, the page gets the person', async () => {
    json(200, signedIn)
    const event = fakeEvent({
      method: 'POST',
      path: 'sign-in',
      headers: { origin: 'https://cms.example', 'x-forwarded-for': '203.0.113.9' },
      body: new TextEncoder().encode(JSON.stringify({ email: maja.email, password: 'pw' })),
      sessions: { resonans_session: { accessToken: 'old', refreshToken: 'old-rt' } },
    })
    const answer = await accountAction(event)
    expect(answer).toEqual({ user: { sub: 'p1', name: maja.name, email: maja.email } })
    expect(JSON.stringify(answer)).not.toContain('rss_')
    expect(event.sessions.resonans_session).toEqual({
      kind: 'account',
      user: { sub: 'p1', name: maja.name, email: maja.email },
      accessToken: 'rss_secret',
      expiresAt: Date.parse('2030-01-01T00:00:00Z') / 1000,
    })
    const [url, init] = api.mock.calls[0]
    expect(url).toBe('http://api:3000/api/v1/auth/sign-in')
    expect(init).toMatchObject({ method: 'POST', redirect: 'manual' })
    expect(init.headers).toEqual({ accept: 'application/json', 'content-type': 'application/json', 'x-forwarded-for': '203.0.113.9, 10.0.0.5' })
    expect(JSON.parse(init.body)).toEqual({ email: maja.email, password: 'pw' })
  })

  it('starts a session from an answer that carries it under signedIn', async () => {
    json(201, { signedIn, acceptance: { orgId: 'o1' } })
    expect(await post('sign-up', { name: maja.name, password: 'p', invitation: 't' })).toEqual({
      acceptance: { orgId: 'o1' },
      user: { sub: 'p1', name: maja.name, email: maja.email },
    })
  })

  describe('a sign-in that needs a code (US-R016)', () => {
    const waiting = { secondStep: { token: 'rsc_half', expiresAt: '2030-01-01T00:00:00Z' } }
    const code = (sessions: FakeEvent['sessions'], body: unknown = { code: '123456' }) =>
      fakeEvent({ method: 'POST', path: 'second-step', headers: { origin: 'https://cms.example' }, body: new TextEncoder().encode(JSON.stringify(body)), sessions })

    it.each(['sign-in', 'redeem-link', 'confirm'])('keeps the half-finished %s in the cookie, in place of a session', async (action) => {
      json(200, waiting)
      const event = fakeEvent({
        method: 'POST',
        path: action,
        headers: { origin: 'https://cms.example' },
        body: new TextEncoder().encode('{}'),
        sessions: { resonans_session: { accessToken: 'old', user: { sub: 'old' } } },
      })
      expect(await accountAction(event)).toEqual({ secondStep: true })
      expect(event.sessions.resonans_session).toEqual({ pending: 'rsc_half' })
    })

    it('is nobody: /auth/me and the proxy refuse it without asking the API', async () => {
      const sessions = { resonans_session: { pending: 'rsc_half' } }
      await expect(me(fakeEvent({ sessions }))).rejects.toMatchObject({ statusCode: 401 })
      await expect(proxy(fakeEvent({ path: 'api/v1/me', sessions }))).rejects.toMatchObject({ statusCode: 401 })
      expect(api).not.toHaveBeenCalled()
    })

    it('starts the session for the code, with the token of the cookie and not one from the page', async () => {
      json(200, signedIn)
      const event = code({ resonans_session: { pending: 'rsc_half' } }, { code: '123456', token: 'rsc_other' })
      expect(await accountAction(event)).toEqual({ user: { sub: 'p1', name: maja.name, email: maja.email } })
      expect(JSON.parse(api.mock.calls[0][1].body)).toEqual({ code: '123456', token: 'rsc_half' })
      expect(event.sessions.resonans_session).toMatchObject({ kind: 'account', accessToken: 'rss_secret' })
      expect(event.sessions.resonans_session).not.toHaveProperty('pending')
    })

    it('stays for another try after a wrong code', async () => {
      json(403, { code: 'code' })
      const event = code({ resonans_session: { pending: 'rsc_half' } })
      expect(await accountAction(event)).toEqual({ code: 'code' })
      expect(event.sessions.resonans_session).toEqual({ pending: 'rsc_half' })
    })

    it('never reaches the page from an action that signs nobody in', async () => {
      json(200, waiting)
      const event = fakeEvent({ method: 'POST', path: 'forgot-password', headers: { origin: 'https://cms.example' }, body: new TextEncoder().encode('{}') })
      expect(await accountAction(event)).toEqual({})
    })

    it('is over when the cookie holds none', async () => {
      const event = code({})
      expect(await accountAction(event)).toEqual({ code: 'sign_in_expired' })
      expect(event.response.status).toBe(410)
      expect(api).not.toHaveBeenCalled()
    })
  })

  it('passes a refusal through with its status and Retry-After, and starts nothing', async () => {
    json(429, { error: 'too many', code: 'throttled' }, { 'retry-after': '60' })
    const event = fakeEvent({
      method: 'POST',
      path: 'sign-in',
      headers: { origin: 'https://cms.example' },
      body: new TextEncoder().encode('{}'),
    })
    expect(await accountAction(event)).toEqual({ error: 'too many', code: 'throttled' })
    expect(event.response).toMatchObject({ status: 429, headers: { 'retry-after': 60 } })
    expect(event.sessions.resonans_session ?? {}).toEqual({})
  })

  it('never signs in from an action that does not, and never hands out a token', async () => {
    json(200, signedIn)
    expect(await post('forgot-password', { email: maja.email })).toEqual({})
  })

  it('maps each action to its API route', async () => {
    const routes: Record<string, string> = {
      confirm: 'auth/confirm',
      'confirm-email': 'auth/email/confirm',
      'resend-confirmation': 'auth/confirm/resend',
      'email-link': 'auth/email-link',
      'redeem-link': 'auth/email-link/redeem',
      'forgot-password': 'auth/password/forgot',
      'reset-password': 'auth/password/reset',
    }
    for (const [action, path] of Object.entries(routes)) {
      json(204, null)
      await post(action, {})
      expect(api.mock.lastCall?.[0]).toBe(`http://api:3000/api/v1/${path}`)
    }
  })

  it('refuses an unknown action, a cross-origin post and a body that is not an object', async () => {
    await expect(post('sign-out', {})).rejects.toMatchObject({ statusCode: 404 })
    await expect(post('sign-in', {}, { headers: { origin: 'https://evil.example' } })).rejects.toMatchObject({ statusCode: 403 })
    await expect(post('sign-in', [1])).rejects.toMatchObject({ statusCode: 400 })
    expect(api).not.toHaveBeenCalled()
  })

  it('says the API could not be reached rather than refusing', async () => {
    api.mockRejectedValue(new Error('ECONNREFUSED'))
    await expect(post('sign-in', {})).rejects.toMatchObject({ statusCode: 502 })
  })

  it('reads a non-JSON answer as empty', async () => {
    api.mockResolvedValue(new Response('<html>', { status: 500 }))
    expect(await post('sign-in', {})).toEqual({})
  })

  it('offers single sign-on in the config only when this server can start it', async () => {
    json(200, { accounts: true, email: true, sso: true })
    expect(await accountConfig(fakeEvent())).toEqual({ accounts: true, email: true, sso: false })
    api.mockResolvedValue(new Response('', { status: 500 }))
    await expect(accountConfig(fakeEvent())).rejects.toMatchObject({ statusCode: 502 })
  })

  it('reads the installation theme from the API before anyone signs in (US-R384)', async () => {
    json(200, { name: 'Acme', theme: { ink: '#000000' } })
    expect(await theme(fakeEvent())).toEqual({ name: 'Acme', theme: { ink: '#000000' } })
    expect(api.mock.lastCall?.[0]).toBe('http://api:3000/api/v1/installation/theme')
    expect(api.mock.lastCall?.[1].headers.authorization).toBeUndefined()
    api.mockResolvedValue(new Response('', { status: 500 }))
    await expect(theme(fakeEvent())).rejects.toMatchObject({ statusCode: 502 })
  })

  it('shows and declines an invitation by a well-formed token only', async () => {
    const token = 'a'.repeat(43)
    json(200, { orgName: 'Acme' })
    expect(await invitation(fakeEvent({ path: token }))).toEqual({ orgName: 'Acme' })
    expect(api.mock.lastCall?.[0]).toBe(`http://api:3000/api/v1/invitation-links/${token}`)
    await expect(invitation(fakeEvent({ path: '../auth/config' }))).rejects.toMatchObject({ statusCode: 404 })
    json(204, null)
    const event = fakeEvent({ method: 'POST', path: token, headers: { origin: 'https://cms.example' } })
    expect(await decline(event)).toEqual({})
    expect(event.response.status).toBe(204)
    await expect(decline(fakeEvent({ method: 'POST', path: 'x', headers: { origin: 'https://cms.example' } }))).rejects.toMatchObject({ statusCode: 404 })
  })

  const account = () => ({ resonans_session: { kind: 'account', accessToken: 'rss_secret', expiresAt: 4102444800, user: { sub: 'p1' } } })

  it('/auth/me answers for an account session, with no switch, and the name and address as they are now', async () => {
    json(200, { provider: 'resotone', name: maja.name, email: maja.email })
    const event = fakeEvent({ sessions: account() })
    expect(await me(event)).toEqual({ user: { sub: 'p1', name: maja.name, email: maja.email }, kind: 'account', canSwitch: false })
    expect(api.mock.calls[0][0]).toBe('http://api:3000/api/v1/me/account')
    expect(api.mock.calls[0][1].headers.authorization).toBe('Bearer rss_secret')
    expect(event.sessions.resonans_session.user).toEqual({ sub: 'p1', name: maja.name, email: maja.email })
  })

  it('/auth/me keeps the stored person when the API cannot say', async () => {
    json(503, { error: 'down' })
    expect(await me(fakeEvent({ sessions: account() }))).toEqual({ user: { sub: 'p1' }, kind: 'account', canSwitch: false })
  })

  it('/auth/me ends an account session the API no longer knows', async () => {
    json(401, { error: 'invalid token' })
    const event = fakeEvent({ sessions: account() })
    await expect(me(event)).rejects.toMatchObject({ statusCode: 401 })
    expect(event.sessions.resonans_session).toEqual({})
  })

  it('/proxy sends the account session as the bearer', async () => {
    json(200, {})
    await proxy(fakeEvent({ path: 'api/v1/me', sessions: account() }))
    expect(api.mock.calls[0][1].headers.authorization).toBe('Bearer rss_secret')
  })

  it('an expired account session is no session', async () => {
    const event = fakeEvent({ sessions: { resonans_session: { ...account().resonans_session, expiresAt: 1 } } })
    await expect(me(event)).rejects.toMatchObject({ statusCode: 401 })
    expect(event.sessions.resonans_session).toEqual({})
  })

  describe('logout', () => {
    const out = (sessions = account()) => fakeEvent({ method: 'POST', headers: { origin: 'https://cms.example' }, sessions })

    it('ends the session at the API, then here', async () => {
      json(204, null)
      const event = out()
      expect(await logout(event)).toEqual({ redirect: '/login' })
      expect(api.mock.calls[0][0]).toBe('http://api:3000/api/v1/auth/sign-out')
      expect(api.mock.calls[0][1].headers.authorization).toBe('Bearer rss_secret')
      expect(event.sessions.resonans_session).toEqual({})
    })

    it('treats a session the API no longer knows as ended', async () => {
      json(401, { error: 'invalid token' })
      expect(await logout(out())).toEqual({ redirect: '/login' })
    })

    it('keeps the session when the API could not end it', async () => {
      json(503, { error: 'down' })
      const event = out()
      await expect(logout(event)).rejects.toMatchObject({ statusCode: 502 })
      expect(event.sessions.resonans_session.accessToken).toBe('rss_secret')
    })

    it('clears a single sign-on session left from a configuration without it', async () => {
      const event = out({ resonans_session: { accessToken: 'at', idToken: 'id' } } as never)
      expect(await logout(event)).toEqual({ redirect: '/login' })
      expect(event.sessions.resonans_session).toEqual({})
      expect(api).not.toHaveBeenCalled()
    })
  })

  it('cannot refresh a leftover single sign-on session without single sign-on', async () => {
    const event = fakeEvent({ sessions: { resonans_session: { accessToken: 'at', refreshToken: 'rt', expiresAt: 1, user: { sub: 'u' } } } })
    await expect(me(event)).rejects.toMatchObject({ statusCode: 401 })
    expect(client.refreshTokenGrant).not.toHaveBeenCalled()
  })
})

describe('the second sign-in step (US-R015)', () => {
  const now = () => Math.floor(Date.now() / 1000)
  const sent = () => client.buildAuthorizationUrl.mock.calls[0]![1 as never] as unknown as Record<string, string>
  async function comeBack(step: boolean, claims: Record<string, unknown> = {}) {
    client.discovery.mockResolvedValue({ serverMetadata: () => ({ issuer: runtime.issuer, jwks_uri: `${runtime.issuer}/jwks` }) })
    vi.stubGlobal('fetch', async () => new Response(JSON.stringify({ keys: [{ ...trusted.jwk, kid: 'k1', alg: 'ES256' }] }), { headers: { 'content-type': 'application/json' } }))
    client.authorizationCodeGrant.mockResolvedValue(tokens({ id_token: await idToken(claims) }))
    const event = fakeEvent({ path: 'auth/callback?code=c&state=s', sessions: { resonans_login: { verifier: 'v', state: 's', nonce: 'n', next: '/members', step } } })
    expect(redirects(await callback(event))).toBe('/members')
    return event
  }

  it('sends the configured parameters only when the step is asked for', async () => {
    runtime.secondStepParams = 'acr_values=mfa&max_age=60'
    await login(fakeEvent({ query: {} }))
    expect(sent()).not.toHaveProperty('acr_values')
    client.buildAuthorizationUrl.mockClear()
    const event = fakeEvent({ query: { step: '1', next: '/members' } })
    await login(event)
    expect(sent()).toMatchObject({ acr_values: 'mfa', max_age: '60', state: 'the-state' })
    expect(event.sessions.resonans_login).toMatchObject({ step: true, next: '/members' })
  })

  it.each(['state=x', 'redirect_uri=https://evil.example', 'acr_values=mfa&nonce=x', 'request=x'])('refuses parameters that would replace the login\'s own: %s', (params) => {
    runtime.secondStepParams = params
    expect(() => oidc.oidcSettings()).toThrow('NUXT_OIDC_SECOND_STEP_PARAMS')
  })

  it('tells the page that a login was made for the step, and only then', async () => {
    expect(await me(await comeBack(true))).toMatchObject({ stepAsked: true })
    expect(await me(await comeBack(false))).toMatchObject({ stepAsked: false })
  })

  it('takes the end of the sign-in from the login and never moves it', async () => {
    runtime.signInEndsClaim = 'sign_in_ends_at'
    const end = now() + 600
    const event = await comeBack(false, { sign_in_ends_at: end })
    expect(event.sessions.resonans_session!.endsAt).toBe(end)
    client.refreshTokenGrant.mockResolvedValue(tokens({ id_token: await idToken({ sign_in_ends_at: end + 9999 }) }))
    event.sessions.resonans_session!.expiresAt = now()
    expect(await oidc.accessToken(event as never, s())).toBe('the-access-token')
    expect(event.sessions.resonans_session!.endsAt).toBe(end)
  })

  it('ends the session at that time, with a token that is still good and without a refresh', async () => {
    const event = fakeEvent({ sessions: { resonans_session: { accessToken: 'at', refreshToken: 'rt', expiresAt: now() + 3600, endsAt: now() - 1 } } })
    expect(await oidc.accessToken(event as never, s())).toBeNull()
    expect(event.sessions.resonans_session).toEqual({})
    expect(client.refreshTokenGrant).not.toHaveBeenCalled()
  })

  it.each([[{}], [{ sign_in_ends_at: 'soon' }]])('has no end when the provider does not say one: %j', async (claims) => {
    runtime.signInEndsClaim = 'sign_in_ends_at'
    expect((await comeBack(false, claims)).sessions.resonans_session!.endsAt).toBeUndefined()
  })
})

// US-R382 AC-9: the client secret goes to the provider's token endpoint, which
// openid-client calls, and nowhere else: not in an answer, an error, a request
// to the API or a log line. What a page is given is tested in settings.test.ts.
describe('the client secret', () => {
  it('is in no answer, no error, no log line and no other request', async () => {
    const secret = 'the-secret-of-this-client'
    runtime.clientSecret = secret
    const seen: unknown[] = []
    const consoles = (['log', 'info', 'warn', 'error', 'debug'] as const).map((k) =>
      vi.spyOn(console, k).mockImplementation((...a: unknown[]) => void seen.push(a.map(String))),
    )
    const before = globalThis.fetch
    vi.stubGlobal('fetch', async (url: unknown, init?: RequestInit) => {
      seen.push(String(url), init?.headers, String(init?.body))
      return Response.json(String(url).includes('jwks') ? { keys: [{ ...trusted.jwk, kid: 'k1', alg: 'ES256' }] } : { accounts: true })
    })
    const run = async (handler: (e: FakeEvent) => Promise<unknown>, event: FakeEvent) => {
      const answer = await handler(event).catch((e: Error) => ({ error: e.message }))
      seen.push(answer, event.response, event.sessions)
    }
    const waiting = () => ({ resonans_login: { verifier: 'v', state: 'the-state', nonce: 'n', next: '/' } })
    const loggedIn = () => ({ resonans_session: { accessToken: 'at', idToken: 'it' } })
    const back = () => fakeEvent({ path: 'auth/callback?code=abc&state=the-state', sessions: waiting() })
    try {
      await oidc.startSingleSignOn()
      await run(login, fakeEvent())
      client.authorizationCodeGrant.mockResolvedValueOnce(tokens({ id_token: await idToken() }))
      await run(callback, back())
      client.authorizationCodeGrant.mockRejectedValueOnce(new Error('invalid_client'))
      await run(callback, back())
      await run(me, fakeEvent({ sessions: loggedIn() }))
      await run(accountConfig, fakeEvent())
      await run(theme, fakeEvent())
      await run(proxy, fakeEvent({ path: 'documents', sessions: loggedIn() }))
      await run(logout, fakeEvent({ method: 'POST', headers: { origin: 'https://cms.example' }, sessions: loggedIn() }))
      // And with settings that are refused, and a provider that is down.
      runtime.secondStepParams = 'client_id=x'
      await run(login, fakeEvent())
      Object.assign(runtime, { secondStepParams: '', issuer: 'https://idp.example/down' })
      client.discovery.mockRejectedValue(new Error('provider down'))
      await oidc.startSingleSignOn()
      await run(login, fakeEvent())
    } finally {
      consoles.forEach((c) => c.mockRestore())
      vi.stubGlobal('fetch', before)
    }
    const all = JSON.stringify(seen)
    expect(all).toContain('/login?reason=provider')
    expect(all).toContain('the-access-token')
    expect(client.discovery.mock.calls[0][2]).toBe(secret)
    expect(all).not.toContain(secret)
  })
})
