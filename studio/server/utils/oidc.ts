// OpenID Connect for the editor (ADR 0001): this Nitro server is the OIDC
// client — a confidential backend-for-frontend. The browser never holds a
// token. It holds one sealed, HttpOnly session cookie, and every editor API
// call goes through /proxy, which adds the bearer here on the server.
//
// 🔴 WHY THE TOKEN STAYS ON THE SERVER.
//    The editor renders user-authored HTML, and Resotone has had a stored XSS
//    (resotone#52). A token in page memory is readable by any script that gets
//    into the page; a token that never reaches the page is not. That is the
//    whole reason for the extra hop.
//
// 🔴 PROVIDER-NEUTRAL BY CONSTRUCTION.
//    Only the issuer URL is configured; every endpoint comes from discovery,
//    and openid-client refuses a discovery document whose `issuer` differs from
//    the configured one. Nothing here names a provider.
import { readFileSync } from 'node:fs'
import type { H3Event } from 'h3'
import * as client from 'openid-client'
import { createRemoteJWKSet, jwtVerify, type JWTPayload } from 'jose'

/** What the editor's server needs in either sign-in mode: Resotone's own
 *  accounts, single sign-on, or both. */
export interface EditorSettings {
  /** Externally visible origin of the editor, e.g. https://cms.example.com. */
  editorUrl: string
  /** Where the Resotone API answers from this server, e.g. http://resotone:3000. */
  apiUrl: string
  sessionSecret: string
}

export interface OidcSettings extends EditorSettings {
  issuer: string
  clientId: string
  clientSecret: string
  scopes: string
  allowInsecure: boolean
  /** Logout must end the provider session: without an end_session_endpoint it
   *  fails instead of ending only the editor's session. */
  requireProviderLogout: boolean
  /** RFC 8707 resource indicator sent with the authorization request, or ''.
   *  Some providers (BetterAuth's oauthProvider among them) issue a JWT access
   *  token only when the grant is bound to a resource, and an opaque one
   *  otherwise, which the API cannot verify. Empty = the parameter is not sent,
   *  since other providers may refuse a resource they do not know. */
  resource: string
  /** Authorization parameters that ask the provider for a second sign-in step
   *  (US-R015), sent only when a person is sent there for it. */
  secondStepParams: Record<string, string>
  /** The ID token claim that says when the sign-in ends (Unix seconds), or ''. */
  signInEndsClaim: string
}

/** What the login itself decides; a setting may not replace any of it. */
const PROTOCOL_PARAMS = [
  'client_id', 'client_secret', 'redirect_uri', 'response_type', 'response_mode', 'scope', 'state', 'nonce',
  'code_challenge', 'code_challenge_method', 'resource', 'request', 'request_uri',
]

function secondStepParams(raw: string): Record<string, string> {
  const params = Object.fromEntries(new URLSearchParams(raw))
  const taken = PROTOCOL_PARAMS.filter((p) => p in params)
  if (taken.length) {
    throw createError({ statusCode: 500, statusMessage: `NUXT_OIDC_SECOND_STEP_PARAMS may not set ${taken.join(', ')}` })
  }
  return params
}

/** The settings, or null when OIDC is not configured (dev mode). Throws when
 *  OIDC is half-configured: an issuer without the rest is a deployment
 *  mistake, and falling back to dev mode would open the editor. */
export function oidcSettings(): OidcSettings | null {
  const str = setting('oidc')
  if (!str('issuer')) return null
  const s: OidcSettings = {
    ...editorFields(),
    issuer: str('issuer'),
    clientId: str('clientId'),
    clientSecret: secret('oidc', 'clientSecret', 'NUXT_OIDC_CLIENT_SECRET'),
    scopes: str('scopes') || 'openid profile email',
    // Exactly "1", like the server's own waivers: "true" and "" stay closed.
    allowInsecure: str('allowInsecure') === '1',
    requireProviderLogout: str('requireProviderLogout') === '1',
    resource: str('resource'),
    secondStepParams: secondStepParams(str('secondStepParams')),
    signInEndsClaim: str('signInEndsClaim'),
  }
  warnIfInsecure(s)
  const missing = (['clientId', 'clientSecret', 'editorUrl', 'apiUrl', 'sessionSecret'] as const).filter((k) => !s[k])
  if (missing.length) {
    throw createError({ statusCode: 500, statusMessage: `OIDC issuer is set but ${missing.join(', ')} is not` })
  }
  checkSecret(s)
  return s
}

/** One block of the runtime config, every value read back as a string. Nuxt
 *  parses NUXT_* environment values (destr): "1" arrives as the NUMBER 1, and a
 *  numeric-looking secret would too, so waivers compare like with like —
 *  measured: without this, NUXT_OIDC_ALLOW_INSECURE=1 never matched '1'. */
function setting(block: 'oidc' | 'editor') {
  const raw = ((useRuntimeConfig() as Record<string, unknown>)[block] ?? {}) as Record<string, unknown>
  return (k: string) => (raw[k] === undefined || raw[k] === null ? '' : String(raw[k]))
}

const secretFiles = new Map<string, string>()

/** A secret setting: NAME, or the content of the file NAME_FILE names, without
 *  its last line break. Both set is an error, and so is a file that cannot be
 *  read or is empty. A file is read once: a new secret takes a restart, like
 *  every setting. */
function secret(block: 'oidc' | 'editor', key: string, name: string): string {
  const str = setting(block)
  const file = str(`${key}File`)
  if (!file) return str(key)
  const refuse = (why: string) => createError({ statusCode: 500, statusMessage: `${name}_FILE: ${why}` })
  if (str(key)) throw refuse(`set either ${name} or ${name}_FILE, not both`)
  let value = secretFiles.get(file)
  if (value === undefined) {
    try {
      value = readFileSync(file, 'utf8').replace(/[\r\n]+$/, '')
    } catch {
      throw refuse('cannot read the file')
    }
    if (!value) throw refuse('the file is empty')
    secretFiles.set(file, value)
  }
  return value
}

/** The editor's own settings: NUXT_EDITOR_URL, NUXT_EDITOR_API_URL and
 *  NUXT_EDITOR_SESSION_SECRET, or, as before accounts existed, their
 *  NUXT_OIDC_ names, which keep working. */
function editorFields(): EditorSettings {
  const editor = setting('editor')
  const oidc = setting('oidc')
  return {
    editorUrl: (editor('url') || oidc('editorUrl')).replace(/\/$/, ''),
    apiUrl: (editor('apiUrl') || oidc('apiUrl')).replace(/\/$/, ''),
    sessionSecret:
      secret('editor', 'sessionSecret', 'NUXT_EDITOR_SESSION_SECRET') ||
      secret('oidc', 'sessionSecret', 'NUXT_OIDC_SESSION_SECRET'),
  }
}

function checkSecret(s: EditorSettings) {
  if (s.sessionSecret.length < 32) {
    throw createError({ statusCode: 500, statusMessage: 'NUXT_EDITOR_SESSION_SECRET must be at least 32 characters' })
  }
}

/** 🔴 THE LOGIN SWITCH, AND IT IS A POSITIVE OPT-IN. The editor's server signs
 *  people in when it is told where the API is (NUXT_EDITOR_API_URL), or when
 *  single sign-on is configured; then every editor call goes through /proxy
 *  with the session's token. Neither = dev mode (null): no sign-in, tenant
 *  from X-Dev-Tenant. Half a configuration is refused, never dev mode. */
export function editorSettings(): EditorSettings | null {
  const o = oidcSettings()
  if (o) return o
  const s = editorFields()
  if (!s.apiUrl) return null
  const missing = (['editorUrl', 'sessionSecret'] as const).filter((k) => !s[k])
  if (missing.length) {
    throw createError({ statusCode: 500, statusMessage: `the editor's API address is set but ${missing.join(', ')} is not` })
  }
  checkSecret(s)
  return s
}

let warnedInsecure = false
/** Waiving transport checks is for a throwaway local stack. Say so on every
 *  process start that does it, so it cannot sit unnoticed in a real deploy. */
function warnIfInsecure(s: OidcSettings) {
  if (!s.allowInsecure || warnedInsecure) return
  warnedInsecure = true
  console.warn(
    'NUXT_OIDC_ALLOW_INSECURE=1: the provider is reached over plain http. ' +
      'Use it only for a local trial, never in production.',
  )
}

/** The signing algorithms accepted for an ID token: the same set the API takes
 *  for access tokens. `none` and the HMAC family are never on it. */
export const ID_TOKEN_ALGORITHMS = ['RS256', 'ES256', 'EdDSA']

const keySets = new Map<string, ReturnType<typeof createRemoteJWKSet>>()

/** Verifies an ID token against the keys the provider publishes: signature,
 *  pinned algorithm, issuer, audience, expiry, nonce and a non-empty subject.
 *  Throws on any failure. The token-endpoint response is trusted over TLS by
 *  the OIDC spec, but the signature is checked anyway, so a token is never
 *  believed on the strength of the channel alone. */
export async function verifyIdToken(
  s: OidcSettings,
  config: client.Configuration,
  idToken: string,
  nonce: string,
): Promise<JWTPayload & { sub: string }> {
  const meta = config.serverMetadata()
  if (!meta.jwks_uri) throw new Error('provider publishes no jwks_uri')
  let keys = keySets.get(meta.jwks_uri)
  if (!keys) {
    keys = createRemoteJWKSet(new URL(meta.jwks_uri))
    keySets.set(meta.jwks_uri, keys)
  }
  const { payload } = await jwtVerify(idToken, keys, {
    algorithms: ID_TOKEN_ALGORITHMS,
    issuer: meta.issuer ?? s.issuer,
    audience: s.clientId,
    requiredClaims: ['exp', 'sub'],
    clockTolerance: 60,
  })
  if (payload.nonce !== nonce) throw new Error('ID token nonce mismatch')
  if (typeof payload.sub !== 'string' || !payload.sub) throw new Error('ID token has no subject')
  return payload as JWTPayload & { sub: string }
}

/** The UserInfo `sub` is not the ID token's: OIDC Core 5.3.4 forbids using
 *  the response, and the access token may speak for someone else. */
export class SubjectMismatchError extends Error {
  constructor() {
    super('UserInfo subject differs from the ID token subject')
  }
}

const str = (v: unknown) => (typeof v === 'string' && v ? v : undefined)

/** Who logged in, for display. OIDC Core lets a provider put `email` and
 *  `name` in the ID token or only in the UserInfo response (5.4, 5.5), so the
 *  ID token is read first and UserInfo fills what it lacks. A UserInfo request
 *  that fails costs only the display claims: the login stands, shown by `sub`.
 *  A UserInfo answer for another subject throws SubjectMismatchError. */
export async function editorUser(
  config: client.Configuration,
  accessToken: string | undefined,
  idClaims: JWTPayload & { sub: string },
): Promise<EditorUser> {
  const user: EditorUser = { sub: idClaims.sub, email: str(idClaims.email), name: str(idClaims.name) }
  if ((user.email && user.name) || !accessToken || !config.serverMetadata().userinfo_endpoint) return user
  let info: Record<string, unknown>
  try {
    // The subject is compared here rather than by openid-client, so a mismatch
    // is told apart from an unreachable endpoint.
    info = (await client.fetchUserInfo(config, accessToken, client.skipSubjectCheck)) as Record<string, unknown>
  } catch {
    return user
  }
  if (info.sub !== idClaims.sub) throw new SubjectMismatchError()
  return { sub: user.sub, email: user.email ?? str(info.email), name: user.name ?? str(info.name) }
}

/** Seconds to wait for the provider. A person is waiting for the answer. */
const PROVIDER_TIMEOUT = 10
/** A discovery document is read again after an hour, so what the provider
 *  changes arrives without a restart. While it cannot be read, the last good
 *  one is used and another try waits a minute. */
const REREAD_AFTER = 60 * 60_000
const RETRY_AFTER = 60_000

let discovered: { key: string; config: client.Configuration; rereadAt: number } | null = null

/** The provider's discovery document, kept per process. A first read that
 *  fails is not kept, so single sign-on works at the next try once the
 *  provider is reachable. */
export async function oidcConfig(s: OidcSettings): Promise<client.Configuration> {
  const key = `${s.issuer}|${s.clientId}`
  if (discovered?.key !== key) return discover(s, key)
  if (Date.now() >= discovered.rereadAt) {
    discovered.rereadAt = Date.now() + RETRY_AFTER
    discover(s, key).catch((e) => console.warn(`single sign-on: ${unread(e)}; the last one is still used`))
  }
  return discovered.config
}

async function discover(s: OidcSettings, key: string): Promise<client.Configuration> {
  const config = await client.discovery(new URL(s.issuer), s.clientId, s.clientSecret, undefined, {
    timeout: PROVIDER_TIMEOUT,
    ...(s.allowInsecure ? { execute: [client.allowInsecureRequests] } : {}),
  })
  discovered = { key, config, rereadAt: Date.now() + REREAD_AFTER }
  return config
}

const unread = (e: unknown) =>
  `the provider's discovery document could not be read (${e instanceof Error ? e.message : 'unknown error'})`

/** Reads the discovery document when the server starts, so the log says at
 *  once whether single sign-on can work. It never stops the start: password
 *  sign-in does not need the provider, and the next single sign-on reads it
 *  again. */
export async function startSingleSignOn(): Promise<void> {
  try {
    const s = oidcSettings()
    if (!s) return
    await oidcConfig(s)
    console.info(`single sign-on: ready, with ${s.issuer}`)
  } catch (e) {
    console.warn(`single sign-on: ${unread(e)}; it is read again when somebody uses it`)
  }
}

/** Whether the provider can ask the user to choose again at login: discovery
 *  lists `select_account` in `prompt_values_supported` (OpenID Connect
 *  Discovery 1.0). A provider with organizations or several accounts uses that
 *  prompt to let the user pick which one the new token is for; the editor shows
 *  "Switch project" only when it is advertised, since a provider that does not
 *  support a prompt may answer the login with an error. False when discovery
 *  fails: the switch is optional, and /auth/me must not fail for it. */
export async function supportsSelectAccount(s: OidcSettings): Promise<boolean> {
  try {
    const supported = (await oidcConfig(s)).serverMetadata().prompt_values_supported
    return Array.isArray(supported) && supported.includes('select_account')
  } catch {
    return false
  }
}

export function redirectUri(s: OidcSettings): string {
  return `${s.editorUrl}/auth/callback`
}

/** Where the provider is told to send the editor after logout. It must be
 *  registered at the provider for this client exactly as written. */
export function postLogoutRedirectUri(s: OidcSettings): string {
  return `${s.editorUrl}/login`
}

/** Where to send the editor after login: a path on this editor, or the start
 *  page. A pattern on the raw string is not enough, because the browser's URL
 *  parser rewrites what it reads. So the value is resolved with the same WHATWG
 *  parser, and the result must have this editor's origin and a path that does
 *  not start with `//` (which a browser reads as a host in a Location header). */
export function safeNext(raw: unknown, editorUrl: string): string {
  if (typeof raw !== 'string' || raw === '') return '/'
  const origin = new URL(editorUrl).origin
  let u: URL
  try {
    u = new URL(raw, origin)
  } catch {
    return '/'
  }
  if (u.origin !== origin || u.pathname.startsWith('//')) return '/'
  return u.pathname + u.search + u.hash
}

// --- Sessions --------------------------------------------------------------

export interface EditorUser {
  sub: string
  email?: string
  name?: string
}

export interface EditorSession {
  /** 'account' is a Resotone account: accessToken is its session token, with
   *  no refresh. Absent is a single sign-on session. */
  kind?: 'account'
  user?: EditorUser
  /** A Resotone sign-in that waits for a code (US-R016). It opens nothing at
   *  the API, and a session with only this is nobody's. */
  pending?: string
  accessToken?: string
  refreshToken?: string
  /** Epoch seconds. */
  expiresAt?: number
  /** Kept only to end the session at the provider: the id_token_hint on logout. */
  idToken?: string
  /** Epoch seconds: when the provider said this sign-in ends. Set at login and
   *  never moved by a refresh. */
  endsAt?: number
  /** This login was made to use a second sign-in step. */
  stepAsked?: boolean
}

interface LoginTransaction {
  verifier?: string
  state?: string
  nonce?: string
  next?: string
  step?: boolean
}

// A sealed cookie is capped by the browser at about 4 kB. Measured, not hoped:
// the session is sealed after every write and refused above this size, with a
// message that says why, rather than silently losing the cookie.
const MAX_SEALED = 3800

function secure(s: EditorSettings): boolean {
  return s.editorUrl.startsWith('https://')
}

/** The editor session: Strict, so no cross-site request ever carries it. */
export function sessionConfig(s: EditorSettings) {
  return {
    name: 'resonans_session',
    password: s.sessionSecret,
    maxAge: 60 * 60 * 8,
    cookie: { httpOnly: true, secure: secure(s), sameSite: 'strict' as const, path: '/' },
  }
}

/** The login transaction (PKCE verifier, state, nonce) lives only between the
 *  redirect to the provider and the callback. It must be Lax: the callback is a
 *  top-level navigation FROM the provider's site, and a Strict cookie is not
 *  sent on it. Ten minutes, then it is useless. */
function loginConfig(s: OidcSettings) {
  return {
    name: 'resonans_login',
    password: s.sessionSecret,
    maxAge: 600,
    cookie: { httpOnly: true, secure: secure(s), sameSite: 'lax' as const, path: '/auth' },
  }
}

export async function editorSession(event: H3Event, s: EditorSettings) {
  return useSession<EditorSession>(event, sessionConfig(s))
}

export async function loginTransaction(event: H3Event, s: OidcSettings) {
  return useSession<LoginTransaction>(event, loginConfig(s))
}

/** When the provider said the sign-in ends, or undefined when it does not say. */
export function signInEnds(s: OidcSettings, claims: JWTPayload): number | undefined {
  const at = s.signInEndsClaim ? claims[s.signInEndsClaim] : undefined
  return typeof at === 'number' && at > 0 ? at : undefined
}

/** Seals the provider's tokens into the session. `login` is what only a new
 *  sign-in decides; a refresh leaves it as it was. */
export async function saveTokens(
  event: H3Event,
  s: OidcSettings,
  tokens: client.TokenEndpointResponse & client.TokenEndpointResponseHelpers,
  login?: Pick<EditorSession, 'user' | 'endsAt' | 'stepAsked'>,
) {
  const session = await editorSession(event, s)
  const expiresIn = tokens.expiresIn()
  await session.update({
    ...login,
    accessToken: tokens.access_token,
    // A refresh response may omit the refresh token, meaning "keep the old one".
    refreshToken: tokens.refresh_token ?? session.data.refreshToken,
    // A refresh response may carry no ID token; the hint from login stays usable.
    idToken: tokens.id_token ?? session.data.idToken,
    expiresAt: expiresIn ? Math.floor(Date.now() / 1000) + expiresIn : undefined,
  })
  const sealed = await sealSession(event, sessionConfig(s))
  if (sealed.length > MAX_SEALED) {
    await session.clear()
    throw createError({
      statusCode: 500,
      statusMessage: `the provider's tokens seal to ${sealed.length} bytes, over the ${MAX_SEALED}-byte cookie budget — use shorter access tokens (fewer claims) for this client`,
    })
  }
}

/** A usable access token, refreshed when it is within 30 s of expiry. Null
 *  means "log in again"; the session is cleared so the next answer is honest. */
export async function accessToken(event: H3Event, s: EditorSettings): Promise<string | null> {
  const session = await editorSession(event, s)
  const { accessToken: at, refreshToken: rt, expiresAt, endsAt } = session.data
  if (!at) return null
  const now = Math.floor(Date.now() / 1000)
  // The provider ended the sign-in: a token that is still good does not
  // prolong it.
  if (endsAt && endsAt <= now) {
    await session.clear()
    return null
  }
  if (!expiresAt || expiresAt - 30 > now) return at
  if (!rt) {
    await session.clear()
    return null
  }
  // Only a single sign-on session has a refresh token; one left over from a
  // configuration that no longer has single sign-on cannot be refreshed.
  const o = oidcSettings()
  if (!o) {
    await session.clear()
    return null
  }
  try {
    const tokens = await client.refreshTokenGrant(await oidcConfig(o), rt)
    await saveTokens(event, o, tokens)
    return tokens.access_token
  } catch {
    await session.clear()
    return null
  }
}

/** State-changing requests must come from the editor's own origin. The
 *  session cookie is SameSite=Strict already; this is the second lock, and it
 *  fails closed when the browser sends neither header. */
export function assertSameOrigin(event: H3Event, s: EditorSettings) {
  const method = event.method
  if (method === 'GET' || method === 'HEAD') return
  const origin = getRequestHeader(event, 'origin')
  if (origin) {
    if (origin === new URL(s.editorUrl).origin) return
  } else if (getRequestHeader(event, 'sec-fetch-site') === 'same-origin') {
    return
  }
  throw createError({ statusCode: 403, statusMessage: 'cross-origin request refused' })
}


