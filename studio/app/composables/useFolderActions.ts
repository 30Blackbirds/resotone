// What a folder's menu does (US-R110, US-R126): a new folder, a new page in it,
// rename and delete. EditorFolderDialogs shows the questions.
import { readOpenPage, useNewPageFolder, usePagesChanged } from '~/composables/usePageActions'
import { apiError, describe } from '~/utils/editor/errors'
import type { PageFolder } from '~/utils/editor/types'

export type FolderAction = 'page' | 'folder' | 'rename' | 'delete'

/** The question on screen. A new folder is made in `folder`, null for the top. */
export type FolderQuestion = { ask: 'new'; folder: PageFolder | null } | { ask: 'rename' | 'delete'; folder: PageFolder }

export function useFolderActions() {
  const { t } = useT()
  const shell = useShell()
  const question = useState<FolderQuestion | null>('folder-question', () => null)
  const changed = usePagesChanged()
  const { chosen } = useNewPageFolder()
  const why = (e: unknown) => describe(t, 'other', apiError(e))

  /** Throws when it was not made. The new folder is the chosen one. */
  async function create(name: string, inside: PageFolder | null) {
    const f = await useResonans().editor.createFolder(name, inside?.id ?? null)
    track('folder.created')
    chosen.value = f.id
    changed.value++
  }

  /** Throws when it was not renamed; then no address changed. */
  async function rename(f: PageFolder, name: string) {
    await useResonans().editor.renameFolder(f.id, name)
    track('folder.renamed')
    changed.value++
    await readOpenPage()
  }

  /** Throws when it was not deleted. */
  async function remove(f: PageFolder) {
    await useResonans().editor.deleteFolder(f.id)
    track('folder.deleted')
    if (chosen.value === f.id) chosen.value = null
    changed.value++
  }

  function run(action: FolderAction, folder: PageFolder) {
    if (action === 'page') {
      chosen.value = folder.id
      shell.openDialog('new-document')
    } else question.value = action === 'folder' ? { ask: 'new', folder } : { ask: action, folder }
  }

  return { question, run, create, rename, remove, why }
}
