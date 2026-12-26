// The account actions that need no session: each is a fixed API route, and
// only the ones marked signIn may start a session. A name not on the list is a
// 404, so this is not a way to reach any other API route. The one marked
// pending finishes a sign-in whose token only the cookie holds (US-R016).
const ACTIONS: Record<string, { path: string; signIn?: boolean; pending?: boolean }> = {
  'sign-in': { path: 'auth/sign-in', signIn: true },
  'second-step': { path: 'auth/second-step', signIn: true, pending: true },
  'sign-up': { path: 'auth/accounts', signIn: true },
  confirm: { path: 'auth/confirm', signIn: true },
  'confirm-email': { path: 'auth/email/confirm' },
  'resend-confirmation': { path: 'auth/confirm/resend' },
  'email-link': { path: 'auth/email-link' },
  'redeem-link': { path: 'auth/email-link/redeem', signIn: true },
  'forgot-password': { path: 'auth/password/forgot' },
  'reset-password': { path: 'auth/password/reset' },
}

export default defineEventHandler(async (event) => {
  const s = editorSettings()
  if (!s) throw createError({ statusCode: 404 })
  assertSameOrigin(event, s)
  const action = ACTIONS[getRouterParam(event, 'action') ?? '']
  if (!action) throw createError({ statusCode: 404 })
  const body = await readBody(event).catch(() => null)
  if (!body || typeof body !== 'object' || Array.isArray(body)) {
    throw createError({ statusCode: 400, statusMessage: 'a JSON object is expected' })
  }
  if (action.pending) {
    const { pending } = (await editorSession(event, s)).data
    if (!pending) {
      setResponseStatus(event, 410)
      return { code: 'sign_in_expired' }
    }
    body.token = pending
  }
  const res = await callApi(event, s, 'POST', action.path, body)
  const retryAfter = Number(res.retryAfter)
  if (Number.isFinite(retryAfter) && retryAfter > 0) setResponseHeader(event, 'retry-after', retryAfter)
  setResponseStatus(event, res.status)
  return present(event, s, res.body, !!action.signIn && res.status < 300)
})
