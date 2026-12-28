// The project's folders of pages, the same list for the page tree, the dialogs
// and Info (US-R110, US-R123).
import type { PageFolder } from '~/utils/editor/types'

export function usePageFolders() {
  const project = useWorkspace().project.value?.id ?? ''
  const read = useState<{ project: string; folders: PageFolder[] | null }>('page-folders', () => ({ project, folders: null }))
  if (read.value.project !== project) read.value = { project, folders: null }
  const folders = computed(() => read.value.folders ?? [])

  /** Throws when they could not be read; the list from before stays. */
  async function load() {
    const found = await useResonans().editor.folders()
    if (read.value.project === project) read.value = { project, folders: found }
  }
  /** Reads them where nobody has yet. */
  const ensure = async () => {
    if (!read.value.folders) await load()
  }
  return { folders, load, ensure }
}
