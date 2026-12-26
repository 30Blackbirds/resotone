// Resotone's own accounts, seen from the editor's server. The API does the
// work (passwords, links, mail, limits); this server keeps the session token
// it returns in the sealed cookie, exactly where a single sign-on token lives,
// so the page never holds either.
//
// 🔴 THE TOKEN NEVER REACHES THE PAGE.
//    Every answer that signs someone in is rewritten here: the token goes into
//    the cookie and the page gets the person, nothing else.
import type { H3Event } from 'h3'
import type { EditorSettings, EditorUser } from './oidc'

export interface ApiAnswer {
  status: number
  body: Record<string, unknown> | null
  retryAfter: string | null
}

/** The client's address chain for the API's rate limits: what the proxy in
 *  front of this server said, then that proxy's own address. The API reads it
 *  from the right and only while each hop is one it trusts, so a client that
 *  writes its own X-Forwarded-For changes nothing. */
export function forwardedFor(event: H3Event): string {
  const incoming = getRequestHeader(event, 'x-forwarded-for')
  const peer = getRequestIP(event)
  return [incoming, peer].filter(Boolean).join(', ')
}

/** One call to the API's /api/v1/<path>. An unreachable API is a 502 that says
 *  so, never an answer that looks like a refusal. */
export async function callApi(
  event: H3Event,
  s: EditorSettings,
  method: string,
  path: string,
  body?: unknown,
  bearer?: string,
): Promise<ApiAnswer> {
  const headers: Record<string, string> = { accept: 'application/json' }
  const xff = forwardedFor(event)
  if (xff) headers['x-forwarded-for'] = xff
  if (body !== undefined) headers['content-type'] = 'application/json'
  if (bearer) headers.authorization = `Bearer ${bearer}`
  let res: Response
  try {
    res = await apiFetch(`${s.apiUrl}/api/v1/${path}`, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      redirect: 'manual',
    }, event.context?.otel?.ctx)
  } catch {
    throw createError({ statusCode: 502, statusMessage: 'the Resotone API could not be reached' })
  }
  const text = await res.text()
  let parsed: unknown = null
  try {
    parsed = text ? JSON.parse(text) : null
  } catch {
    parsed = null
  }
  const json = parsed && typeof parsed === 'object' && !Array.isArray(parsed) ? (parsed as Record<string, unknown>) : null
  return { status: res.status, body: json, retryAfter: res.headers.get('retry-after') }
}

interface SignedIn {
  token: string
  expiresAt: string
  person: { id: string; name?: string; email?: string }
}

function isSignedIn(v: unknown): v is SignedIn {
  const o = v as SignedIn | null
  return !!o && typeof o.token === 'string' && typeof o.expiresAt === 'string' && typeof o.person?.id === 'string'
}

/** Starts an account session from the API's answer. Whatever session there was
 *  is cleared first, so a new sign-in never inherits an old cookie. */
export async function startAccountSession(event: H3Event, s: EditorSettings, signed: SignedIn): Promise<EditorUser> {
  const session = await editorSession(event, s)
  await session.clear()
  const user: EditorUser = { sub: signed.person.id, name: signed.person.name || undefined, email: signed.person.email || undefined }
  const expires = Math.floor(Date.parse(signed.expiresAt) / 1000)
  await session.update({ kind: 'account', user, accessToken: signed.token, expiresAt: Number.isFinite(expires) ? expires : undefined })
  return user
}

/** The API's answer as the page may see it. When signIn is set and the answer
 *  signs someone in (a session at the top level or under signedIn), the
 *  session starts here and the page gets `user`. An answer that wants a code
 *  first (US-R016) leaves its token in the cookie, in place of a session, and
 *  the page gets `secondStep: true`. Tokens are removed always. */
export async function present(
  event: H3Event,
  s: EditorSettings,
  body: Record<string, unknown> | null,
  signIn: boolean,
): Promise<Record<string, unknown>> {
  if (!body) return {}
  const signed = isSignedIn(body) ? body : isSignedIn(body.signedIn) ? body.signedIn : null
  const out: Record<string, unknown> = { ...body }
  for (const k of ['token', 'expiresAt', 'person', 'signedIn', 'secondStep']) delete out[k]
  const pending = (body.secondStep as { token?: unknown } | undefined)?.token
  if (signed && signIn) out.user = await startAccountSession(event, s, signed)
  else if (typeof pending === 'string' && signIn) {
    const session = await editorSession(event, s)
    await session.clear()
    await session.update({ pending })
    out.secondStep = true
  }
  return out
}
