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
import { useToast } from '@grundtone/vue'
import { mayLeavePage, stayOnPage, useOverlayDirty } from '~/composables/useLeaveGuard'
import { isSection, matchShortcut, type ActionId, type NewItemId, type PaletteItem, type SectionId } from '~/utils/shell'

/** Provided inside an overlay, so a page shown there leaves out what the
 *  overlay's window already gives: its own title and route tabs. */
export const IN_OVERLAY: InjectionKey<boolean> = Symbol('in-overlay')

/** The dialogs the shell itself opens. */
export type DialogId = 'shortcuts' | 'api' | 'new-project' | 'new-organisation' | 'invitations' | 'leave-project' | 'language' | 'new-document' | 'bin'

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
  /** Set by a section that holds unsaved changes, so leaving it asks first. */
  const overlayDirty = useOverlayDirty()
  /** An upload asked for from New or the palette, for Media to pick up. */
  const uploadRequest = useState<UploadEntry | null>('shell-upload', () => null)
  // "Component or content type" was chosen in the New menu: Components opens
  // its dialog, and takes the request back.
  const newComponent = useState<boolean>('shell-new-component', () => false)
  /** "Add a webhook" was pressed in Getting started, for Webhooks to pick up. */
  const newWebhook = useState<boolean>('shell-new-webhook', () => false)
  /** The title of the page under an overlay, set by the editor. */
  const pageTitle = useState<string>('shell-page-title', () => '')

  /** The open overlay: only inside a project, and only a known section. */
  const overlay = computed<SectionId | null>(() => {
    const o = route.query.overlay
    return workspace.projectOpen.value && isSection(o) ? o : null
  })

  function withoutOverlay(): LocationQuery {
    const { overlay: _o, tab: _t, field: _f, ...rest } = route.query
    return rest
  }

  /** Opens a section over the page, replacing an open one (US-R101). False
   *  when the person stayed with the unsaved changes in the open one: the
   *  leave guard asks, and the router then answers with why it stopped.
   *  `at` is the place in it, for a section that has places in the address. */
  async function openSection(id: SectionId, at: { tab?: string; field?: string } = {}): Promise<boolean> {
    menu.value = null
    if (overlay.value === id) return true
    // One overlay at a time: another section replaces it, in the history too.
    const query = { ...withoutOverlay(), overlay: id, ...at }
    if (await (overlay.value ? router.replace({ query }) : router.push({ query }))) return false
    overlayDirty.value = false
    track('shell.overlay_opened', { section: id })
    return true
  }

  /** Closes the overlay, asking first when it holds unsaved changes. */
  async function closeOverlay() {
    const section = overlay.value
    if (!section || (await router.push({ query: withoutOverlay() }))) return
    overlayDirty.value = false
    track('shell.overlay_closed', { section })
  }

  function openDialog(id: DialogId) {
    menu.value = null
    palette.value = false
    dialog.value = id
    if (id === 'shortcuts') track('shell.shortcuts_opened')
    if (id === 'api') track('help.api_reference_opened')
  }

  function openPalette() {
    if (palette.value) return
    menu.value = null
    palette.value = true
    track('search.opened')
  }

  function togglePalette() {
    if (palette.value) palette.value = false
    else openPalette()
  }

  /** Opens Media and asks it for the file picker (US-R276). */
  async function requestUpload(entry: UploadEntry) {
    if (await openSection('media')) uploadRequest.value = entry
  }

  /** Opens Webhooks and asks it for the dialog that adds one (US-R301). */
  async function requestWebhook() {
    newWebhook.value = await openSection('settings', { tab: 'webhooks' })
  }

  /** What an item of the New menu does (US-R102). A document and
   *  a project get their dialog; a component, the one in Components. */
  async function chooseNew(id: NewItemId) {
    menu.value = null
    track('shell.new_menu_item_chosen', { item: id })
    if (id === 'document') openDialog('new-document')
    else if (id === 'upload') await requestUpload('new_menu')
    else if (id === 'component') newComponent.value = await openSection('components')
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
    if (id === 'new-document') openDialog('new-document')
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
  /** Ends the session, asking first when something is unsaved (US-R010). */
  async function logOut() {
    menu.value = null
    logoutFailed.value = false
    if (!(await mayLeavePage())) return
    try {
      // With OIDC the browser is on its way to the login page already.
      if (await useAuth().signOut()) return
    } catch {
      logoutFailed.value = true
      stayOnPage()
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
    uploadRequest,
    newComponent,
    newWebhook,
    pageTitle,
    logoutFailed,
    openSection,
    closeOverlay,
    openDialog,
    openPalette,
    togglePalette,
    requestUpload,
    requestWebhook,
    chooseNew,
    newProject,
    runAction,
    openPaletteItem,
    logOut,
  }
}

// --- The editor's commands (US-R105) ---

export type EditorCommand = 'save' | 'publish' | 'undo' | 'redo'
/** False says the command had nothing to do with what has the focus. */
type Commands = Partial<Record<EditorCommand, () => unknown>>

// Module state, not useState: functions are not state to serialise. There is
// at most one editor on the page, and one in the overlay over it.
const registered = shallowRef<{ commands: Commands; inOverlay: boolean }[]>([])

/** The save, publish, undo and redo of the editor on top, for the shortcuts
 *  and the palette. An editor registers them while it is mounted. With an
 *  overlay open only an editor inside it counts, never the page behind. */
export function useEditorCommands() {
  const { overlay } = useShell()
  const { t } = useT()
  /** `canPublish` is whether the person's role may publish: when it may not,
   *  the shortcut and the palette say so and publish nothing (US-R106). */
  function register(commands: Commands, canPublish?: Readonly<Ref<boolean>>) {
    const toast = useToast()
    const { publish } = commands
    if (canPublish) commands = { ...commands, publish: () => (canPublish.value ? publish?.() : void toast.info(t('You cannot publish'))) }
    const entry = { commands, inOverlay: inject(IN_OVERLAY, false) }
    onMounted(() => (registered.value = [...registered.value, entry]))
    onBeforeUnmount(() => (registered.value = registered.value.filter((r) => r !== entry)))
  }
  const find = (id: EditorCommand) =>
    registered.value.findLast((r) => r.inOverlay === (overlay.value !== null))?.commands[id]
  /** Runs a command; false when no editor offers it, or it is not for it. */
  function run(id: EditorCommand): boolean {
    const fn = find(id)
    return !!fn && fn() !== false
  }
  const has = (id: EditorCommand) => !!find(id)
  return { register, run, has }
}

// --- The keyboard (US-R105, US-R106) ---

/** Listens for the shell's shortcuts while the shell is on screen. Esc is not
 *  here: each dialog, menu and overlay closes itself on Esc, the one on top
 *  first, because focus is inside the one on top. */
export function useShellKeys(enabled: Ref<boolean>) {
  const shell = useShell()
  const editor = useEditorCommands()
  const apple = isApplePlatform()
  /** Whether a dialog is open over the editor on top. The overlay is a dialog
   *  too, but its editor is inside it. */
  const behindDialog = () =>
    document.querySelectorAll('[role="dialog"][aria-modal="true"]').length > (shell.overlay.value ? 1 : 0)

  function onKey(e: KeyboardEvent) {
    if (!enabled.value || e.defaultPrevented) return
    const id = matchShortcut(e, apple, isTypingTarget(document.activeElement))
    if (!id || id === 'close') return
    if (id === 'search') {
      e.preventDefault()
      shell.togglePalette()
    } else if (id === 'help') {
      // It would take the place of a dialog that is open, and what it holds.
      e.preventDefault()
      if (behindDialog()) return
      shell.openDialog('shortcuts')
    } else if (!behindDialog() && editor.run(id)) {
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
