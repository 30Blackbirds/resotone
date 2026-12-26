// The second sign-in step (US-R015). The API refuses a role that asks for one
// until this sign-in used it. Studio reads that beforehand from
// GET /api/v1/me, and shows why in place of the page; where a role was raised
// in the meantime, the refusal itself opens the same words as a dialog over
// the page, so unsaved work stays. Nothing here sends anybody away by itself:
// only the button does, so a provider that sends people back without the step
// cannot start a loop.
import { mayLeavePage } from '~/composables/useLeaveGuard'
import { errorStatus } from '~/utils/shell'

/** The pages about the person themselves, which use no role. */
const PERSONAL = ['/account', '/profile']

export function isSecondStepRefusal(e: unknown): boolean {
  return errorStatus(e) === 403 && (e as { data?: { code?: unknown } | null }).data?.code === 'second_step_required'
}

export function useSecondStep() {
  const auth = useAuth()
  const route = useRoute()
  const dialog = useState<boolean>('second-step-dialog', () => false)

  /** The role the page on screen is used in asks for the step. */
  const needed = computed(() => {
    if (PERSONAL.includes(route.path)) return false
    const ws = useWorkspace()
    // The overview and the organisation's own page belong to no project.
    const ofOrg = route.path === '/' || route.path === '/organization'
    return ((ofOrg ? null : ws.project.value) ?? ws.org.value)?.needsSecondStep === true
  })
  /** The overview says it itself: opening it is what leaves a project. */
  const inPlaceOfPage = computed(() => needed.value && route.path !== '/')

  /** Why the person cannot go on: the step was not used, the provider sent
   *  them back without it, or it is their Resotone account that needs a code
   *  from an app (US-R016). */
  const reason = computed<'missing' | 'returned' | 'own'>(() =>
    auth.kind.value === 'account' ? 'own' : auth.stepAsked.value ? 'returned' : 'missing',
  )

  /** A call was refused for the step. */
  function refused() {
    if (!needed.value) dialog.value = true
  }

  /** Sends the person to the provider, or to set an app up on My account, and
   *  back to where they are. */
  async function start() {
    if (!(await mayLeavePage())) return
    track('account.second_step_started')
    const here = globalThis.location.pathname + globalThis.location.search + globalThis.location.hash
    if (reason.value !== 'own') return auth.signInWithStep(here)
    dialog.value = false
    useShell().dialog.value = null // this may be shown in one of the shell's own
    await navigateTo({ path: '/account', query: { setup: '1', next: here } })
  }

  /** The step was used in this session: the page, and what was typed in it,
   *  is there again. */
  async function used() {
    await useWorkspace().loadMe()
    dialog.value = false
  }

  return { needed, inPlaceOfPage, reason, dialog, refused, start, used }
}
