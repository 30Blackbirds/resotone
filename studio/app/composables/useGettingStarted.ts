// How far the open project is with Getting started (US-R300 to US-R306), one
// state for the menu bar and the guide itself. Marks and choices are the
// project's; whether it is in the menu bar is the person's own.
//
// A change shows at once and is taken back when it could not be saved.
import { useToast } from '@grundtone/vue'
import { mayMark, type GettingStarted, type StartView, type StepId } from '~/utils/gettingStarted'

export function useGettingStarted() {
  const { t } = useT()
  const api = useResonans()
  const toast = useToast()
  const ws = useWorkspace()
  const kept = useState<{ project: string; state: GettingStarted } | null>('getting-started', () => null)
  const failedFor = useState<string | null>('getting-started-failed', () => null)
  /** The view last open, so it is still there when a step led elsewhere. */
  const view = useState<StartView>('getting-started-view', () => 'steps')

  const projectId = computed(() => ws.project.value?.id ?? null)
  const state = computed(() => (kept.value && kept.value.project === projectId.value ? kept.value.state : null))
  const failed = computed(() => failedFor.value !== null && failedFor.value === projectId.value)
  const canMark = computed(() => mayMark(ws.role.value))

  /** Reads it again: someone else may have marked a step. */
  async function load(): Promise<void> {
    const project = projectId.value
    if (!project || !ws.role.value) return
    failedFor.value = null
    try {
      const fresh = await api.gettingStarted()
      if (projectId.value === project) kept.value = { project, state: fresh }
    } catch {
      if (projectId.value === project) failedFor.value = project
    }
  }

  /** Puts `change` in the state, unless another project was opened. */
  function put(project: string, change: (s: GettingStarted) => Partial<GettingStarted>) {
    if (kept.value?.project === project) kept.value = { project, state: { ...kept.value.state, ...change(kept.value.state) } }
  }

  /** Shows a change, saves it, and takes it back when that failed. */
  async function save(change: (s: GettingStarted) => Partial<GettingStarted>, back: (s: GettingStarted) => Partial<GettingStarted>, send: () => Promise<unknown>): Promise<boolean> {
    const project = projectId.value
    if (!project) return false
    put(project, change)
    try {
      await send()
      return true
    } catch {
      put(project, back)
      toast.error(t('Could not save, try again'))
      return false
    }
  }

  const without = (all: StepId[], ids: readonly StepId[]) => all.filter((id) => !ids.includes(id))
  /** Marks steps as done, or takes the mark away. */
  function mark(ids: readonly StepId[], done: boolean): Promise<boolean> {
    // Only what changes, so that taking it back leaves the other marks alone.
    const changed = ids.filter((id) => state.value?.done.includes(id) !== done)
    const on = (s: GettingStarted) => ({ done: [...without(s.done, changed), ...changed] })
    const off = (s: GettingStarted) => ({ done: without(s.done, changed) })
    return save(done ? on : off, done ? off : on, () => api.updateGettingStarted({ done: Object.fromEntries(ids.map((id) => [id, done])) }))
  }

  /** Chooses the kind of site or the framework, for everybody. Who may not
   *  change the project sees the other code, and saves nothing. */
  async function choose(choice: Partial<Pick<GettingStarted, 'source' | 'framework'>>): Promise<boolean> {
    const { source = '', framework = '' } = state.value ?? {}
    return save(() => choice, () => ({ source, framework }), async () => canMark.value && api.updateGettingStarted(choice))
  }

  /** Out of the person's menu bar, or back in it: only once it is saved. */
  async function setDismissed(dismissed: boolean): Promise<boolean> {
    const saved = await save(() => ({}), () => ({}), () => api.dismissGettingStarted(dismissed))
    if (saved && projectId.value) put(projectId.value, () => ({ dismissed }))
    return saved
  }

  return { state, failed, view, canMark, load, mark, choose, setDismissed }
}
