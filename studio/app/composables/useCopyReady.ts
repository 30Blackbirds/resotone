// Says that a copied project is ready, and which of its files were missing in
// the storage (US-R319).
import { useToast } from '@grundtone/vue'
import { missingFilesNote } from '~/utils/projects'

export function useCopyReady() {
  const { t } = useT()
  const toast = useToast()
  const api = useOrganisations()
  return async (copy: { id: string; name: string }, from: string) => {
    toast.success(t('{name} is ready', { name: copy.name }))
    const { duplicate } = await api.duplicates(from).catch(() => ({ duplicate: null }))
    if (duplicate?.projectId === copy.id && duplicate.missingFiles) toast.warning(missingFilesNote(t, duplicate.missingFiles))
  }
}
