// The shell's state (US-R101-R106, US-R276): overlays in the address, the
// discard question, New, the palette's rows and the keyboard.
import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { navigateTo, resetNuxt, route, router, stubNuxt, track } from '~/test/nuxt'
import { album } from '../../test/fake'

// Fake names from rockfaker (seed 42); ids, slugs and keys stay structural.
const DOC = album(0).title

stubNuxt()
const projectOpen = ref(true)
const openProject = vi.fn()
const authEnabled = ref(true)
const signOut = vi.fn(async () => false)
vi.stubGlobal('useWorkspace', () => ({
  projectOpen,
  openProject,
  orgs: ref([{ id: 'o1', name: 'KH', projects: [{ id: 'p9', name: 'Other', orgId: 'o1', role: 'admin' }] }]),
}))
vi.stubGlobal('useAuth', () => ({ enabled: authEnabled, signOut }))

const { useShell, useEditorCommands, useShellKeys } = await import('./useShell')

beforeEach(() => {
  resetNuxt()
  projectOpen.value = true
  authEnabled.value = true
  openProject.mockClear()
  signOut.mockReset().mockResolvedValue(false)
})

describe('the overlay (US-R101)', () => {
  it('opens a section into the address and closes it again', async () => {
    const shell = useShell()
    route.query = { view: 'form' }
    await shell.openSection('media')
    expect(route.query).toEqual({ view: 'form', overlay: 'media' })
    expect(shell.overlay.value).toBe('media')
    expect(track).toHaveBeenCalledWith('shell.overlay_opened', { section: 'media' })
    await shell.closeOverlay()
    expect(route.query).toEqual({ view: 'form' })
    expect(shell.overlay.value).toBeNull()
    expect(track).toHaveBeenCalledWith('shell.overlay_closed', { section: 'media' })
  })

  it('replaces one overlay with another, in the history too', async () => {
    const shell = useShell()
    await shell.openSection('media')
    await shell.openSection('lists')
    expect(router.push).toHaveBeenCalledTimes(1)
    expect(router.replace).toHaveBeenCalledTimes(1)
    expect(shell.overlay.value).toBe('lists')
  })

  it('drops the settings tab with the overlay', async () => {
    const shell = useShell()
    route.query = { overlay: 'settings', tab: 'tokens' }
    await shell.openSection('media')
    expect(route.query).toEqual({ overlay: 'media' })
  })

  it('opens nothing outside a project, and ignores an unknown section', () => {
    route.query = { overlay: 'media' }
    projectOpen.value = false
    expect(useShell().overlay.value).toBeNull()
    projectOpen.value = true
    route.query = { overlay: 'editor' }
    expect(useShell().overlay.value).toBeNull()
  })

  it('does nothing for the section already open', async () => {
    const shell = useShell()
    await shell.openSection('media')
    await shell.openSection('media')
    expect(router.push).toHaveBeenCalledTimes(1)
    expect(router.replace).not.toHaveBeenCalled()
  })

  it('closes nothing when nothing is open', async () => {
    await useShell().closeOverlay()
    expect(router.push).not.toHaveBeenCalled()
  })
})

describe('unsaved changes in an overlay (C2)', () => {
  it('asks before closing, and Keep editing stays', async () => {
    const shell = useShell()
    await shell.openSection('settings')
    shell.overlayDirty.value = true
    await shell.closeOverlay()
    expect(shell.pending.value).toEqual({ to: null })
    expect(shell.overlay.value).toBe('settings')
    shell.keepEditing()
    expect(shell.pending.value).toBeNull()
    expect(shell.overlay.value).toBe('settings')
  })

  it('asks before replacing, and Discard goes where it was going', async () => {
    const shell = useShell()
    await shell.openSection('settings')
    shell.overlayDirty.value = true
    await shell.openSection('media')
    expect(shell.pending.value).toEqual({ to: 'media' })
    await shell.discardAndContinue()
    expect(shell.overlay.value).toBe('media')
    expect(shell.overlayDirty.value).toBe(false)
    expect(shell.pending.value).toBeNull()
  })

  it('discarding a close closes', async () => {
    const shell = useShell()
    await shell.openSection('settings')
    shell.overlayDirty.value = true
    await shell.closeOverlay()
    await shell.discardAndContinue()
    expect(shell.overlay.value).toBeNull()
  })
})

describe('New (US-R102) and upload (US-R276)', () => {
  it('starts a document on the new-document page', async () => {
    await useShell().chooseNew('document')
    expect(navigateTo).toHaveBeenCalledWith('/content/new')
    expect(track).toHaveBeenCalledWith('shell.new_menu_item_chosen', { item: 'document' })
  })

  it('opens Media and asks it for the file picker', async () => {
    const shell = useShell()
    await shell.chooseNew('upload')
    expect(shell.overlay.value).toBe('media')
    expect(shell.uploadRequest.value).toBe('new_menu')
  })

  it('opens Components for a component', async () => {
    const shell = useShell()
    await shell.chooseNew('component')
    expect(shell.overlay.value).toBe('components')
  })

  it('opens the dialogs for a project and an organisation', async () => {
    const shell = useShell()
    await shell.chooseNew('project')
    expect(shell.dialog.value).toBe('new-project')
    await shell.chooseNew('organisation')
    expect(shell.dialog.value).toBe('new-organisation')
  })

  it('sends a new project to the local form in dev mode', async () => {
    authEnabled.value = false
    await useShell().chooseNew('project')
    expect(navigateTo).toHaveBeenCalledWith('/spaces/new')
  })

  it('closes the open menu', async () => {
    const shell = useShell()
    shell.menu.value = 'new'
    await shell.chooseNew('organisation')
    expect(shell.menu.value).toBeNull()
  })
})

describe('the palette (US-R103, US-R104)', () => {
  it('toggles, closing any menu', () => {
    const shell = useShell()
    shell.menu.value = 'help'
    shell.togglePalette()
    expect(shell.palette.value).toBe(true)
    expect(shell.menu.value).toBeNull()
    expect(track).toHaveBeenCalledWith('search.opened')
    shell.togglePalette()
    expect(shell.palette.value).toBe(false)
  })

  it('opens a section, a page and a project', async () => {
    const shell = useShell()
    shell.palette.value = true
    await shell.openPaletteItem({ key: 'goto:lists', group: 'goto', title: 'Lists', icon: 'list' })
    expect(shell.overlay.value).toBe('lists')
    expect(shell.palette.value).toBe(false)
    await shell.openPaletteItem({ key: 'page:page/d1', group: 'pages', title: DOC, icon: 'file-text' })
    expect(navigateTo).toHaveBeenCalledWith('/page/d1')
    await shell.openPaletteItem({ key: 'project:p9', group: 'projects', title: 'Other', icon: 'app-window' })
    expect(openProject).toHaveBeenCalledWith(expect.objectContaining({ id: 'p9' }))
    await shell.openPaletteItem({ key: 'project:gone', group: 'projects', title: 'Gone', icon: 'app-window' })
    expect(openProject).toHaveBeenCalledTimes(1)
  })

  it('runs the actions', async () => {
    const shell = useShell()
    await shell.openPaletteItem({ key: 'action:new-document', group: 'actions', title: '', icon: '' })
    expect(navigateTo).toHaveBeenCalledWith('/content/new')
    await shell.runAction('shortcuts')
    expect(shell.dialog.value).toBe('shortcuts')
    await shell.runAction('new-organisation')
    expect(shell.dialog.value).toBe('new-organisation')
    await shell.runAction('new-project')
    expect(shell.dialog.value).toBe('new-project')
    await shell.runAction('upload')
    expect(shell.uploadRequest.value).toBe('palette')
    expect(track).toHaveBeenCalledWith('search.action_run', { action: 'upload' })
  })

  it('publishes through the open editor', async () => {
    const publish = vi.fn()
    const Editor = defineComponent({
      setup() {
        useEditorCommands().register({ publish })
        return () => h('div')
      },
    })
    const w = mount(Editor)
    await useShell().runAction('publish')
    expect(publish).toHaveBeenCalledOnce()
    w.unmount()
    expect(useEditorCommands().has('publish')).toBe(false)
  })
})

describe('logging out', () => {
  it('goes to the login page', async () => {
    await useShell().runAction('log-out')
    expect(signOut).toHaveBeenCalled()
    expect(navigateTo).toHaveBeenCalledWith('/login')
  })

  it('lets the provider take over when it redirects', async () => {
    signOut.mockResolvedValue(true)
    await useShell().logOut()
    expect(navigateTo).not.toHaveBeenCalled()
  })

  it('says so when it failed, and stays', async () => {
    signOut.mockRejectedValue(new Error('down'))
    const shell = useShell()
    await shell.logOut()
    expect(shell.logoutFailed.value).toBe(true)
    expect(navigateTo).not.toHaveBeenCalled()
  })
})

describe('the keyboard (US-R105, US-R106)', () => {
  function withKeys(enabled = true) {
    const on = ref(enabled)
    const Host = defineComponent({
      setup() {
        useShellKeys(on)
        return () => h('input')
      },
    })
    return { w: mount(Host, { attachTo: document.body }), on }
  }
  const key = (k: string, mods: KeyboardEventInit = {}) => {
    const e = new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true, ...mods })
    document.dispatchEvent(e)
    return e
  }
  // jsdom's navigator is not a Mac: the shortcuts are on Ctrl.

  it('opens and closes the palette with Ctrl+K', () => {
    const { w } = withKeys()
    const shell = useShell()
    expect(key('k', { ctrlKey: true }).defaultPrevented).toBe(true)
    expect(shell.palette.value).toBe(true)
    key('k', { ctrlKey: true })
    expect(shell.palette.value).toBe(false)
    expect(track).toHaveBeenCalledWith('shell.shortcut_used', { shortcut: 'search' })
    w.unmount()
  })

  it('opens the shortcuts on ?, but not while typing', () => {
    const { w } = withKeys()
    const shell = useShell()
    key('?')
    expect(shell.dialog.value).toBe('shortcuts')
    shell.dialog.value = null
    ;(w.element as HTMLInputElement).focus()
    w.element.dispatchEvent(new KeyboardEvent('keydown', { key: '?', bubbles: true }))
    expect(shell.dialog.value).toBeNull()
    w.unmount()
  })

  it("runs the editor's save, and never lets the browser save the page", () => {
    const { w } = withKeys()
    const save = vi.fn()
    expect(key('s', { ctrlKey: true }).defaultPrevented).toBe(true)
    const Editor = defineComponent({
      setup() {
        useEditorCommands().register({ save })
        return () => h('div')
      },
    })
    const e = mount(Editor)
    key('s', { ctrlKey: true })
    expect(save).toHaveBeenCalledOnce()
    e.unmount()
    w.unmount()
  })

  it("leaves undo to the browser when no editor offers it", () => {
    const { w } = withKeys()
    expect(key('z', { ctrlKey: true }).defaultPrevented).toBe(false)
    w.unmount()
  })

  it('does nothing on the sign-in screens, or for Esc, or after the page handled the key', () => {
    const { w, on } = withKeys(false)
    const shell = useShell()
    key('k', { ctrlKey: true })
    expect(shell.palette.value).toBe(false)
    on.value = true
    expect(key('Escape').defaultPrevented).toBe(false)
    const handled = new KeyboardEvent('keydown', { key: 'k', ctrlKey: true, bubbles: true, cancelable: true })
    handled.preventDefault()
    document.dispatchEvent(handled)
    expect(shell.palette.value).toBe(false)
    w.unmount()
    key('k', { ctrlKey: true })
    expect(shell.palette.value).toBe(false)
  })
})
