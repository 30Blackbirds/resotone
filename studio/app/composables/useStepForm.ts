// State for one form about the second sign-in step of a Resotone account
// (US-R016): busy while it runs, and a refusal as a sentence, with the field it
// is about.
import { errorCode, errorStatus } from '~/utils/shell'

const FIELDS: Record<string, string> = { current_password: 'password', code: 'code' }

export function useStepForm() {
  const { t } = useT()
  const busy = ref(false)
  const error = ref('')
  const field = ref('')

  /** Whether act went through. */
  async function run(act: () => Promise<unknown>): Promise<boolean> {
    if (busy.value) return false
    busy.value = true
    error.value = field.value = ''
    try {
      await act()
      return true
    } catch (e) {
      const code = errorCode(e)
      const retryAfter = Number((e as { response?: Response }).response?.headers?.get('retry-after')) || undefined
      field.value = FIELDS[code ?? ''] ?? ''
      error.value = refusalText(t, { status: errorStatus(e) ?? 502, code, retryAfter })
      return false
    } finally {
      busy.value = false
    }
  }

  /** The refusal, when it is about this field. */
  const wrong = (name: string) => (field.value === name ? error.value : '')

  return { busy, error, field, wrong, run }
}
