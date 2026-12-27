// "Deleted …" with Undo beside it, after something was taken away.
import { useToast } from '@grundtone/vue'

/** Long enough to read the message and reach the button from the keyboard. */
const STAYS_MS = 10_000

export function useUndoToast() {
  const toast = useToast()
  const { t } = useT()
  return {
    /** Shows what happened; answers with the toast's id. */
    show: (said: string, undo: () => unknown) => toast(said, { duration: STAYS_MS, action: { label: t('Undo'), onClick: () => void undo() } }),
    /** Takes a toast away when its Undo no longer means what it says. */
    dismiss: toast.dismiss,
  }
}
