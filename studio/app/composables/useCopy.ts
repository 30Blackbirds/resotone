// Copies a text and says whether it went well: a browser can refuse.
import { useToast } from '@grundtone/vue'

export function useCopy() {
  const { t } = useT()
  const toast = useToast()
  return async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      toast.success(t('Copied'))
    } catch {
      toast.error(t('Could not copy'))
    }
  }
}
