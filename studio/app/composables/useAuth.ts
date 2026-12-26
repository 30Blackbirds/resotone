// Editor login. The editor's own server holds the session: a Resotone account
// (useAccounts) or single sign-on, where it is the OpenID Connect client (ADR
// 0001). This composable only asks it who is logged in and sends the browser
// to /auth/login or /auth/logout. It never sees a token.
//
// 🔴 THE MODE COMES FROM THE SERVER, NOT FROM A BUILD FLAG.
//    GET /auth/me answers 404 when sign-in is not configured (dev mode: no
//    login, tenant from X-Dev-Tenant, exactly as before), 401 when sign-in is
//    on and nobody is logged in, 200 with the user otherwise. The server decides
//    both sides — whether to require a login and how the API is reached — so
//    the page cannot drift into trusting a header the server no longer reads.
//
// 🔴 AN UNREACHABLE SERVER IS NOT "LOGGED OUT".
//    Any other status throws. "I could not ask" must not collapse into "no
//    session": the route guard shows that as its own message.
export interface AuthUser {
  sub: string
  email?: string
  name?: string
}

/** What to call the signed-in user. A provider may send no name or address
 *  at all (both are optional in OpenID Connect), so `sub` is the last resort;
 *  the result is never "undefined". */
export function userLabel(u: AuthUser | null | undefined): string {
  return u?.name || u?.email || u?.sub || ''
}

export type AuthMode = 'unknown' | 'dev' | 'login'
/** How the session was made: a Resotone account, or single sign-on. */
export type SessionKind = 'account' | 'sso'

export function useAuth() {
  const mode = useState<AuthMode>('auth-mode', () => 'unknown')
  const user = useState<AuthUser | null>('auth-user', () => null)
  const ready = useState<boolean>('auth-ready', () => false)
  // Whether the provider lets the user choose again at login (the server reads
  // its discovery document). With organizations, that is switching project.
  const canSwitch = useState<boolean>('auth-can-switch', () => false)
  const kind = useState<SessionKind | null>('auth-kind', () => null)
  // This sign-in was made to use a second step (US-R015).
  const stepAsked = useState<boolean>('auth-step-asked', () => false)
  // `enabled` is the single source of truth for "is this a logged-in editor?"
  const enabled = computed(() => mode.value === 'login')

  /** Reads the current session. Null means "no session" (or dev mode). */
  async function refresh(): Promise<AuthUser | null> {
    try {
      const r = await $fetch<{ user: AuthUser; kind?: SessionKind; canSwitch?: boolean; stepAsked?: boolean }>('/auth/me')
      mode.value = 'login'
      user.value = r.user
      kind.value = r.kind ?? 'sso'
      canSwitch.value = r.canSwitch === true
      stepAsked.value = r.stepAsked === true
    } catch (e: unknown) {
      const status = (e as { statusCode?: number; status?: number })?.statusCode ?? (e as { status?: number })?.status
      if (status === 404) mode.value = 'dev'
      else if (status === 401) mode.value = 'login'
      else throw e
      user.value = null
      kind.value = null
    }
    ready.value = true
    return user.value
  }

  /** A Resotone account has just signed in through the editor's server. */
  function signedIn(u: AuthUser): void {
    mode.value = 'login'
    user.value = u
    kind.value = 'account'
    canSwitch.value = false
    stepAsked.value = false
    ready.value = true
  }

  /** Leaves the page for the provider's login. `next` must be a path here;
   *  the server re-checks it, so this is a convenience, not the guard. */
  function signIn(next = '/'): void {
    window.location.assign(`/auth/login?next=${encodeURIComponent(next)}`)
  }

  /** Logs in again and lets the user choose which account or organization the
   *  new session is for (`prompt=select_account` at the provider). The tenant
   *  the API serves follows the new token; nothing here names one. */
  function switchProject(next = '/'): void {
    window.location.assign(`/auth/login?switch=1&next=${encodeURIComponent(next)}`)
  }

  /** Signs in again with a second step, and comes back to `next` (US-R015). */
  function signInWithStep(next: string): void {
    window.location.assign(`/auth/login?step=1&next=${encodeURIComponent(next)}`)
  }

  /** Ends the session, at the provider too. Resolves to true when the browser
   *  is being sent away, so the caller should not navigate itself. Throws when
   *  the server could not end it: then the editor is still logged in, and the
   *  user stays shown as such. `next` is where to go instead of the sign-in
   *  screen. */
  async function signOut(next?: string): Promise<boolean> {
    if (mode.value !== 'login') {
      user.value = null
      return false
    }
    const r = await $fetch<{ redirect: string }>('/auth/logout', { method: 'POST' })
    user.value = null
    kind.value = null
    window.location.assign(next ?? r.redirect)
    return true
  }

  return { mode, enabled, user, kind, ready, canSwitch, stepAsked, refresh, signedIn, signIn, switchProject, signInWithStep, signOut }
}
