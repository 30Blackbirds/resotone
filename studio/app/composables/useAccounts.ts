// Resotone's own accounts, seen from the page. Every call goes to the editor's
// own server (/auth/account/...), which talks to the API and keeps the session
// token in its sealed cookie: nothing here ever holds a token, only the
// one-time link tokens that arrive in a mailed link's #fragment.
//
// One place says what each refusal means to a person (refusalText), so every
// screen words "wrong password" or "try again in 3 minutes" the same way.
import { useToast } from '@grundtone/vue'
import type { AuthUser } from './useAuth'
import type { Translate } from '~/utils/shell'

/** What the sign-in screens may offer on this installation. */
export interface AuthConfig {
  installation: string
  accounts: boolean
  email: boolean
  selfRegistration: boolean
  sso: boolean
  ssoName?: string
  supportAddress?: string
  /** Whether anyone signed in may create an organisation; else only the operator. */
  organisationCreation: boolean
  minPasswordLength: number
}

export type AccountAction =
  | 'sign-in'
  | 'second-step'
  | 'sign-up'
  | 'confirm'
  | 'confirm-email'
  | 'resend-confirmation'
  | 'email-link'
  | 'redeem-link'
  | 'forgot-password'
  | 'reset-password'

/** The answer to one account action: ok, or a refusal with the API's stable
 *  code. `user` is set when the action signed someone in. */
export interface AccountAnswer {
  ok: boolean
  status: number
  data: Record<string, unknown>
  user?: AuthUser
  /** The sign-in needs a code first (US-R016). */
  secondStep?: boolean
  code?: string
  field?: string
  /** Seconds, from Retry-After on a 429. */
  retryAfter?: number
}

/** The refusal as a sentence for a person. Unknown codes and server errors
 *  get one honest fallback rather than the API's English text. */
export function refusalText(t: Translate, a: Pick<AccountAnswer, 'status' | 'code' | 'field' | 'retryAfter'>, minPasswordLength = 12): string {
  switch (a.code) {
    case 'credentials':
      return t('Wrong email or password.')
    case 'link_invalid':
      return t('This link is not valid. Check that you opened the whole link from the email.')
    case 'link_expired':
      return t('This link has expired or was already used. Ask for a new one.')
    case 'link_used':
      return t('This link was already used. Sign in with the password you chose.')
    case 'email_taken':
      return t('This address cannot be used.')
    case 'current_password':
      return t('Your current password is wrong.')
    case 'code':
      return t('That code did not work. Each code works once, and a new one comes every 30 seconds.')
    case 'code_unreadable':
      return t('Codes from your app cannot be checked right now. Use a recovery code, then replace the app on My account.')
    case 'sign_in_expired':
      return t('This sign-in took too long. Sign in again.')
    case 'app_setup_expired':
      return t('Setting up the app took too long. Start again.')
    case 'app_wait':
      return t('An app cannot be set up yet. My account says from when.')
    case 'no_app':
      return t('No app is set up any more. Load the page again.')
    case 'sign_up_closed':
      return t('This installation does not let people create accounts. Ask an administrator to invite you.')
    case 'no_mail':
      return t('This installation cannot send email.')
    case 'provider_account':
      return t('Your account is managed by your sign-in provider. Change it there.')
    case 'account_disabled':
      return t('Your account is disabled in every organisation you belong to. Ask one of their owners or admins to enable it.')
    case 'password_common':
      return t('Too many people use this password, so it is easy to guess. Choose another.')
    case 'throttled': {
      const minutes = Math.max(1, Math.ceil((a.retryAfter ?? 60) / 60))
      return t('Too many attempts. Try again in {minutes} min.', { minutes })
    }
    case 'invalid':
      if (a.field === 'password') return t('Use a password of at least {min} characters.', { min: minPasswordLength })
      if (a.field === 'email') return t('Enter one email address.')
      if (a.field === 'name') return t('Enter a name of 1 to 100 characters.')
      return t('Something in the form is not right. Check it and try again.')
  }
  if (a.status === 502 || a.status === 503) return t('We could not reach Resotone. Try again in a moment.')
  return t('Something went wrong. Try again, and let us know if it keeps happening.')
}

/** Reads the token a mailed link carries in its #fragment and removes it from
 *  the address bar, so it is not left in history or shown on screen. The
 *  fragment never reaches a server, which is why the links use it. */
export function takeLinkToken(): string {
  const token = decodeURIComponent(window.location.hash.replace(/^#/, ''))
  if (token) history.replaceState(history.state, '', window.location.pathname + window.location.search)
  return /^[\w-]{20,200}$/.test(token) ? token : ''
}

export function useAccounts() {
  const config = useState<AuthConfig | null>('auth-config', () => null)

  /** The installation's sign-in options, read once. Null in dev mode or when
   *  the server could not say. */
  async function loadConfig(): Promise<AuthConfig | null> {
    if (config.value) return config.value
    try {
      config.value = await $fetch<AuthConfig>('/auth/account/config')
    } catch {
      config.value = null
    }
    return config.value
  }

  /** One account action. Refusals come back as an answer, never as a throw;
   *  only a page that cannot reach its own server throws. */
  async function act(action: AccountAction, body: Record<string, unknown>): Promise<AccountAnswer> {
    const res = await $fetch.raw<Record<string, unknown>>(`/auth/account/${action}`, {
      method: 'POST',
      body,
      ignoreResponseError: true,
    })
    const data = (res._data && typeof res._data === 'object' ? res._data : {}) as Record<string, unknown>
    const retry = Number(res.headers.get('retry-after'))
    const answer: AccountAnswer = { ok: res.ok, status: res.status, data }
    if (res.ok && data.user && typeof data.user === 'object') answer.user = data.user as AuthUser
    if (res.ok && data.secondStep === true) answer.secondStep = true
    if (!res.ok) {
      if (typeof data.code === 'string') answer.code = data.code
      if (typeof data.field === 'string') answer.field = data.field
      if (Number.isFinite(retry) && retry > 0) answer.retryAfter = retry
    }
    if (answer.user) useAuth().signedIn(answer.user)
    return answer
  }

  return { config, loadConfig, act }
}

/** The path to go to after signing in: only a path on this site. */
export function nextPath(next: unknown): string {
  return typeof next === 'string' && next.startsWith('/') && !next.startsWith('//') ? next : '/'
}

/** State for one account form: busy while it runs, and the refusal as a
 *  sentence. `fieldError(name)` is that sentence when the API named the
 *  field, so it shows under the input it is about. */
export function useAccountForm() {
  const { t } = useT()
  const { config, act } = useAccounts()
  const busy = ref(false)
  const error = ref('')
  const answer = ref<AccountAnswer | null>(null)

  /** Runs the action. A sign-in that needs a code first goes to the one page
   *  that asks for it, and from there to `next`. */
  async function submit(action: AccountAction, body: Record<string, unknown>, next = '/'): Promise<AccountAnswer | null> {
    busy.value = true
    error.value = ''
    try {
      const a = await act(action, body)
      answer.value = a
      if (!a.ok) error.value = refusalText(t, a, config.value?.minPasswordLength)
      else if (a.secondStep) await navigateTo({ path: '/login/code', query: { next } })
      return a
    } catch {
      answer.value = null
      error.value = refusalText(t, { status: 502 })
      return null
    } finally {
      busy.value = false
    }
  }

  const fieldError = (field: string) => (answer.value?.field === field ? error.value : '')
  /** The refusal when it is about the form as a whole, not one field. */
  const formError = computed(() => (answer.value?.field ? '' : error.value))

  return { busy, error, answer, formError, fieldError, submit }
}

/** "Send again": asks for the same mail once more and says how it went. The
 *  answer is the same whether an account uses the address or not. */
export function useSendAgain() {
  const { t } = useT()
  const toast = useToast()
  const { busy, error, submit } = useAccountForm()

  async function sendAgain(action: AccountAction, body: Record<string, unknown>) {
    const a = await submit(action, body)
    if (a?.ok) toast.success(t('Sent again. Check your email.'))
    else if (error.value) toast.error(error.value)
  }

  return { busy, sendAgain }
}
