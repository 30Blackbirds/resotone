// Calls to a webhook that a person asks for (US-R333), and what came of them.
// For the Developer's list, for the Publisher's, which holds less, and for
// Waiting in Activity, which has only those that failed.
import { useToast } from '@grundtone/vue'
import { errorText } from '~/utils/errorText'

interface Called {
  id: string
  name: string
  lastCall: { at: string } | null
}

/** `failure` says in words that the last call failed, and '' when it did not. */
export function useWebhookCalls<T extends Called>(list: () => T[], refresh: () => Promise<unknown>, failure: (w: T) => string) {
  const { t } = useT()
  const toast = useToast()
  const api = useResonans()

  /** The webhook an action runs on now; its buttons wait. */
  const busy = ref('')
  async function act(w: T, action: () => Promise<unknown>) {
    if (busy.value) return false
    busy.value = w.id
    try {
      await action()
      return true
    } catch (e) {
      toast.error(errorText(t, e))
      return false
    } finally {
      busy.value = ''
    }
  }

  let gone = false
  onBeforeUnmount(() => (gone = true))
  /** Reads the list until the call that was just asked for has an outcome; a
   *  receiver that is slow is in the list the next time it is read. */
  async function outcome(w: T) {
    const before = w.lastCall?.at
    for (let i = 0; i < 12 && !gone; i++) {
      await new Promise((resolve) => setTimeout(resolve, 1000))
      if (gone) return
      await refresh()
      const now = list().find((x) => x.id === w.id)
      if (!now?.lastCall || now.lastCall.at === before) continue
      const why = failure(now)
      if (why) toast.error(why)
      return
    }
  }
  async function run(w: T) {
    if (!(await act(w, () => api.runWebhook(w.id)))) return
    toast.success(t('Build started'))
    track('webhook.run')
    await outcome(w)
  }
  /** `sent` says that it was. */
  async function retry(w: T, sent: string) {
    if (!(await act(w, () => api.retryWebhook(w.id)))) return
    toast.success(sent)
    track('webhook.retried')
    await outcome(w)
  }
  return { busy, act, outcome, run, retry }
}
