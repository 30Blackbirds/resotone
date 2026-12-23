// The shell's state (US-R100-R106, US-R276): which overlay is open over the
// page, the command palette, the dialog on top, and the one menu that is open.
//
// The overlay lives in the address (?overlay=media), so the page under it
// stays mounted with whatever was typed in it, Back closes the overlay, and an
// overlay can be linked to. Everything else is page state: it does not
// survive a reload, and nothing should.
import type { InjectionKey, Ref } from 'vue'
import type { LocationQuery } from 'vue-router'
import { isApplePlatform, isTypingTarget } from '@grundtone/utils'
import { isSection, matchShortcut, type ActionId, type NewItemId, type PaletteItem, type SectionId } from '~/utils/shell'

/** Provided inside an overlay, so a page shown there leaves out what the
 *  overlay's window already gives: its own title and route tabs. */
export const IN_OVERLAY: InjectionKey<boolean> = Symbol('in-overlay')

/** The dialogs the shell itself opens. */
export type DialogId = 'shortcuts' | 'api' | 'new-project' | 'new-organisation'

/** Where an upload was started from, for `media.upload_started`. */
export type UploadEntry = 'new_menu' | 'palette'

export function useShell() {
  const route = useRoute()
  const router = useRouter()
  const workspace = useWorkspace()

  const palette = useState<boolean>('shell-palette', () => false)
  const dialog = useState<DialogId | null>('shell-dialog', () => null)
  /** The id of the open menu in the menu bar: only one is open at a time. */
  const menu = useState<string | null>('shell-menu', () => null)
  /** Set by a section that holds unsaved changes, so closing it asks first. */
  const overlayDirty = useState<boolean>('shell-overlay-dirty', () => false)
  /** Where the overlay was about to go when it asked to discard: a section,
   *  or null for closing. Undefined when nothing is being asked. */
  const pending = useState<{ to: SectionId | null } | null>('shell-overlay-pending', () => null)
  /** An upload asked for from New or the palette, for Media to pick up. */
  const uploadRequest = useState<UploadEntry | null>('shell-upload', () => null)
  // "Component or content type" was chosen in the New menu: Components opens
  // its dialog, and takes the request back.
  const newComponent = useState<boolean>('shell-new-component', () => false)
  /** The title of the page under an overlay, set by the editor. */
  const pageTitle = useState<string>('shell-page-title', () => '')

  /** The open overlay: only inside a project, and only a known section. */
  const overlay = computed<SectionId | null>(() => {
    const o = route.query.overlay
    return workspace.projectOpen.value && isSection(o) ? o : null
  })

  function withoutOverlay(): LocationQuery {
    const { overlay: _o, tab: _t, ...rest } = route.query
    return rest
  }

  async function go(to: SectionId | null) {
    const from = overlay.value
    overlayDirty.value = false
    pending.value = null
    if (to === null) {
      if (from) track('shell.overlay_closed', { section: from })
      await router.push({ query: withoutOverlay() })
      return
    }
    // One overlay at a time: another section replaces it, in the history too.
    const query = { ...withoutOverlay(), overlay: to }
    if (from) await router.replace({ query })
    else await router.push({ query })
    track('shell.overlay_opened', { section: to })
  }

  /** Opens a section over the page, replacing an open one (US-R101). */
  async function openSection(id: SectionId) {
    menu.value = null
    if (overlay.value === id) return
    if (overlay.value && overlayDirty.value) {
      pending.value = { to: id }
      return
    }
    await go(id)
  }

  /** Closes the overlay, asking first when it holds unsaved changes. */
  async function closeOverlay() {
    if (!overlay.value) return
    if (overlayDirty.value) {
      pending.value = { to: null }
      return
    }
    await go(null)
  }

  /** "Discard" in the confirm: goes where the overlay was going. */
  async function discardAndContinue() {
    const to = pending.value?.to ?? null
    await go(to)
  }

  /** "Keep editing": stays. */
  function keepEditing() {
    pending.value = null
  }

  function openDialog(id: DialogId) {
    menu.value = null
    palette.value = false
    dialog.value = id
    if (id === 'shortcuts') track('shell.shortcuts_opened')
    if (id === 'api') track('help.api_reference_opened')
  }

  function togglePalette() {
    menu.value = null
    palette.value = !palette.value
    if (palette.value) track('search.opened')
  }

  /** Opens Media and asks it for the file picker (US-R276). */
  async function requestUpload(entry: UploadEntry) {
    await openSection('media')
    uploadRequest.value = entry
  }

  /** What an item of the New menu does (US-R102). A document gets the
   *  new-document page; a component, the dialog in Components. */
  async function chooseNew(id: NewItemId) {
    menu.value = null
    track('shell.new_menu_item_chosen', { item: id })
    if (id === 'document') await navigateTo('/content/new')
    else if (id === 'upload') await requestUpload('new_menu')
    else if (id === 'component') {
      await openSection('components')
      newComponent.value = true
    }
    else if (id === 'project') newProject()
    else openDialog('new-organisation')
  }

  /** A new project: signed in, the dialog; in dev mode, the local form. */
  function newProject() {
    if (useAuth().enabled.value) openDialog('new-project')
    else void navigateTo('/spaces/new')
  }

  async function runAction(id: ActionId) {
    palette.value = false
    track('search.action_run', { action: id })
    if (id === 'new-document') await navigateTo('/content/new')
    else if (id === 'publish') useEditorCommands().run('publish')
    else if (id === 'upload') await requestUpload('palette')
    else if (id === 'new-project') newProject()
    else if (id === 'new-organisation') openDialog('new-organisation')
    else if (id === 'shortcuts') openDialog('shortcuts')
    else await logOut()
  }

  /** Opens what a palette row names (US-R103). */
  async function openPaletteItem(item: PaletteItem) {
    const [kind, rest] = [item.key.slice(0, item.key.indexOf(':')), item.key.slice(item.key.indexOf(':') + 1)]
    if (kind === 'action') return runAction(rest as ActionId)
    palette.value = false
    track('search.result_chosen', { group: item.group })
    if (kind === 'goto' && isSection(rest)) await openSection(rest)
    else if (kind === 'page') await navigateTo(`/${rest}`)
    else if (kind === 'project') {
      const p = workspace.orgs.value.flatMap((o) => o.projects).find((x) => x.id === rest)
      if (p) await workspace.openProject(p)
    }
  }

  /** Set when logging out failed: the server kept the session. */
  const logoutFailed = useState<boolean>('shell-logout-failed', () => false)
  async function logOut() {
    menu.value = null
    logoutFailed.value = false
    try {
      // With OIDC the browser is on its way to the login page already.
      if (await useAuth().signOut()) return
    } catch {
      logoutFailed.value = true
      return
    }
    await navigateTo('/login')
  }

  return {
    overlay,
    palette,
    dialog,
    menu,
    overlayDirty,
    pending,
    uploadRequest,
    newComponent,
    pageTitle,
    logoutFailed,
    openSection,
    closeOverlay,
    discardAndContinue,
    keepEditing,
    openDialog,
    togglePalette,
    requestUpload,
    chooseNew,
    newProject,
    runAction,
    openPaletteItem,
    logOut,
  }
}

// --- The editor's commands (US-R105) ---

export type EditorCommand = 'save' | 'publish' | 'undo' | 'redo'
type Commands = Partial<Record<EditorCommand, () => void>>

// Module state, not useState: functions are not state to serialise, and there
// is one editor on screen at a time.
const registered = shallowRef<Commands>({})

/** The open editor's save, publish, undo and redo, for the shortcuts and the
 *  palette. The editor registers them while it is mounted. */
export function useEditorCommands() {
  function register(commands: Commands) {
    registered.value = commands
    onBeforeUnmount(() => {
      if (registered.value === commands) registered.value = {}
    })
  }
  /** Runs a command; false when no editor offers it. */
  function run(id: EditorCommand): boolean {
    const fn = registered.value[id]
    if (!fn) return false
    fn()
    return true
  }
  const has = (id: EditorCommand) => !!registered.value[id]
  return { register, run, has, registered }
}

// --- The keyboard (US-R105, US-R106) ---

/** Listens for the shell's shortcuts while the shell is on screen. Esc is not
 *  here: each dialog, menu and overlay closes itself on Esc, the one on top
 *  first, because focus is inside the one on top. */
export function useShellKeys(enabled: Ref<boolean>) {
  const shell = useShell()
  const editor = useEditorCommands()
  const apple = isApplePlatform()

  function onKey(e: KeyboardEvent) {
    if (!enabled.value || e.defaultPrevented) return
    const id = matchShortcut(e, apple, isTypingTarget(document.activeElement))
    if (!id || id === 'close') return
    if (id === 'search') {
      e.preventDefault()
      shell.togglePalette()
    } else if (id === 'help') {
      e.preventDefault()
      shell.openDialog('shortcuts')
    } else if (editor.run(id)) {
      e.preventDefault()
    } else if (id === 'save') {
      // Nothing to save here, but never the browser's "Save page as".
      e.preventDefault()
      return
    } else {
      // Undo and redo with no editor command stay the browser's, in a field.
      return
    }
    track('shell.shortcut_used', { shortcut: id })
  }

  onMounted(() => document.addEventListener('keydown', onKey))
  onBeforeUnmount(() => document.removeEventListener('keydown', onKey))
}
