// What a page's menu does (US-R125, US-R126): rename, duplicate, to the Bin and
// back, and delete for good. The same from the page tree, the document bar,
// Content and the Bin; EditorPageDialogs shows the questions.
import { useToast } from '@grundtone/vue'
import { mayLeavePage } from '~/composables/useLeaveGuard'
import { useUndoToast } from '~/composables/useUndoToast'
import { apiError, describe, isSlugRefusal } from '~/utils/editor/errors'
import type { Comment, CommentRights, EditorDocument, EditorStatus } from '~/utils/editor/types'
import { atLeast, mayReview, type ProjectRole } from '~/utils/workspace'

/** A page as the menu needs it. */
export interface PageRef {
  id: string
  type: string
  title: string
  slug: string
  folderId?: string
  status: EditorStatus
}

export type PageAction = 'rename' | 'move' | 'duplicate' | 'bin'

/** The question on screen. A taken slug comes with one that is free. */
export type PageQuestion =
  | { ask: 'rename' | 'move' | 'bin' | 'purge'; page: PageRef }
  | { ask: 'slug'; page: PageRef; free: string; why: string; /** The person's own choice was refused too. */ again: boolean; thenOpen: boolean }

/** The page that is open in the editor. */
export interface OpenPage {
  id: () => string
  version: () => number | undefined
  folder: () => string | undefined
  dirty: () => boolean
  save: () => Promise<boolean>
  /** Takes a new title or address in, next to what is not saved. */
  renamed: (d: EditorDocument) => void
  /** Lets the page be left without asking: it is gone. */
  release: () => void
}

// Module state, as in useEditorCommands: one page is open at a time.
const opened = shallowRef<OpenPage | null>(null)

/** The folder a person chose in the page tree, until they open a page. */
const useChosenFolder = () => useState<string | null>('chosen-folder', () => null)

/** Where a new page goes: the chosen folder, else the open page's. */
export function useNewPageFolder() {
  const chosen = useChosenFolder()
  return { chosen, target: computed(() => chosen.value ?? opened.value?.folder() ?? null) }
}

/** The open page's address changed with its folder: reads it, next to what is
 *  not saved. When someone else saved it too, the next save says so. */
export async function readOpenPage() {
  const open = opened.value
  const d = open && (await useResonans().editor.draft(open.id()).catch(() => null))
  if (d && opened.value === open && d.version === open.version()) open.renamed(d)
}

/** Says which page is open, for as long as the caller is mounted. */
export function useOpenPage(page: OpenPage) {
  const chosen = useChosenFolder()
  onMounted(() => {
    opened.value = page
    chosen.value = null
  })
  onBeforeUnmount(() => {
    if (opened.value === page) opened.value = null
  })
}

/** Counts up when a page was made, renamed, deleted or restored, so that every
 *  list of pages on screen reads again. */
export const usePagesChanged = () => useState<number>('pages-changed', () => 0)

/** What the person's role allows. In development mode there is no role, so
 *  everything is offered; the server still decides. */
export function usePageRights() {
  const { role, me } = useWorkspace()
  const canEdit = computed(() => !role.value || atLeast(role.value, 'editor'))
  const canPublish = computed(() => !role.value || atLeast(role.value, 'publisher'))
  // An approval belongs to a person, so there is none in development mode.
  const canReview = computed(() => !!me.value && mayReview(role.value))
  /** What visitors can see takes a Publisher to delete. */
  const canBin = (page: { status: EditorStatus }) => (page.status === 'draft' ? canEdit.value : canPublish.value)
  return { canEdit, canPublish, canReview, canBin }
}

/** The author edits a comment, the author or an Admin deletes it, and the
 *  author or an Editor resolves it (US-R128). */
export function useCommentRights(): CommentRights {
  const { role, me } = useWorkspace()
  const mine = (c: Comment) => !!c.author && c.author === me.value?.person.id
  const orFrom = (least: ProjectRole) => (c: Comment) => mine(c) || !role.value || atLeast(role.value, least)
  return { edit: mine, delete: orFrom('admin'), resolve: orFrom('editor') }
}

export function usePageActions() {
  const { t } = useT()
  const toast = useToast()
  const undoToast = useUndoToast()
  const question = useState<PageQuestion | null>('page-question', () => null)
  const changed = usePagesChanged()

  /** The open page, when it is this one. */
  const openAs = (page: PageRef) => (opened.value?.id() === page.id ? opened.value : null)
  const why = (e: unknown) => describe(t, 'other', apiError(e))

  /** Throws when the title was not saved. */
  async function rename(page: PageRef, title: string) {
    const open = openAs(page)
    const d = await useResonans().editor.rename(page.id, title, open?.version())
    open?.renamed(d)
    track('document.renamed', { type: page.type })
    changed.value++
  }

  /** Puts the page in a folder, null for none. The tree shows it at once;
   *  visitors get the new address when it is published. Throws when it was not
   *  moved. */
  async function move(page: PageRef, folderId: string | null) {
    const open = openAs(page)
    const d = await useResonans().editor.saveDraft(page.id, { folderId, baseVersion: open?.version() })
    open?.renamed(d)
    track('document.moved', { type: page.type })
    changed.value++
  }

  /** Opens a copy. A copy of the open page has what is on screen: that is saved
   *  as a draft first, so nothing is lost by going to the copy. */
  async function duplicate(page: PageRef) {
    const open = openAs(page)
    const unsaved = !!open?.dirty()
    if (open && unsaved) {
      if (!(await open.save())) return // the editor says why
    } else if (!open && !(await mayLeavePage())) return
    try {
      const copy = await useResonans().editor.duplicate(page.id, t('{title} copy', { title: page.title || t('Untitled') }))
      track('document.duplicated', { type: page.type })
      changed.value++
      await navigateTo(`/${copy.type}/${copy.id}`)
      toast.success(unsaved ? t('Your changes were saved as a draft, and are in the copy too') : t('This is the copy, a draft'))
    } catch (e) {
      toast.error(t('Could not duplicate: {message}', { message: why(e) }))
    }
  }

  /** Throws when it was not moved. */
  async function moveToBin(page: PageRef) {
    await useResonans().deleteDocument(page.id)
    track('document.deleted', { type: page.type })
    const open = openAs(page)
    if (open) {
      open.release()
      await navigateTo('/content')
    }
    changed.value++
    undoToast.show(t('Moved to the Bin'), () => restore(page, { thenOpen: !!open }))
  }

  /** Back from the Bin, always as a draft. When another page has taken the
   *  address, asks for a new one. */
  async function restore(page: PageRef, { slug, thenOpen = false }: { slug?: string; thenOpen?: boolean } = {}) {
    try {
      const d = await useResonans().restoreDocument(page.id, slug)
      question.value = null
      track('document.restored', { type: page.type })
      changed.value++
      if (thenOpen) await navigateTo(`/${d.type}/${d.id}`)
      toast.success(t('Restored as a draft'))
    } catch (e) {
      const refused = apiError(e)
      if (isSlugRefusal(refused)) {
        const free = typeof refused.data.free === 'string' ? refused.data.free : (slug ?? page.slug)
        question.value = { ask: 'slug', page, free, why: why(e), again: !!slug, thenOpen }
      } else toast.error(t('Could not restore: {message}', { message: why(e) }))
    }
  }

  /** Throws when it was not deleted. */
  async function purge(page: PageRef) {
    await useResonans().purgeDocument(page.id)
    track('document.purged', { type: page.type })
    changed.value++
    toast.success(t('Deleted for good'))
  }

  function run(action: PageAction, page: PageRef) {
    if (action === 'duplicate') return duplicate(page)
    question.value = { ask: action, page }
  }

  /** Whether moving this page to the Bin loses something that is not saved. */
  const hasUnsaved = (page: PageRef) => !!openAs(page)?.dirty()

  return { question, run, rename, move, moveToBin, restore, purge, why, hasUnsaved }
}
