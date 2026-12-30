// What a page's menu does, with the dialogs that ask, the Bin and New document
// (US-R111, US-R125, US-R126), and a folder's menu (US-R110, US-R126). The API is played; its own rules are tested in
// Go (page_menu_test.go).
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { navigateTo, plugins, resetNuxt, stubNuxt, stubShell, track } from '~/test/nuxt'
import type { Comment, EditorStatus, PageFolder } from '~/utils/editor/types'
import { album, band } from '../../../test/fake'

const toasts: { text: string; undo?: () => void; error?: boolean }[] = []
vi.mock('@grundtone/vue', async (real) => {
  const toast = Object.assign(vi.fn((text: string, o?: { action?: { onClick: () => void } }) => toasts.push({ text, undo: o?.action?.onClick })), {
    success: vi.fn((text: string) => toasts.push({ text })),
    error: vi.fn((text: string) => toasts.push({ text, error: true })),
    dismiss: vi.fn(),
  })
  return { ...(await real<object>()), useToast: () => toast }
})
stubNuxt()
const role = ref<string | null>('publisher')
vi.stubGlobal('useWorkspace', () => ({ role, me: ref({ person: { id: 'u1' } }), project: ref({ id: 'p1' }), projectOpen: ref(true) }))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true) }))
const info = ref<{ binRetentionDays: number } | null>({ binRetentionDays: 30 })
vi.stubGlobal('useInstallation', () => ({ info, load: async () => {} }))
const release = { type: 'release', fields: [] }
const page = { type: 'page', fields: [{ name: 'headline', type: 'string', useAsTitle: true }] }
const api = {
  schema: vi.fn(),
  documentSettings: vi.fn(async () => ({ defaultType: '', specialSlugs: false })),
  createDocument: vi.fn(),
  deleteDocument: vi.fn(),
  restoreDocument: vi.fn(),
  purgeDocument: vi.fn(),
  listDeletedDocuments: vi.fn(),
  editor: { rename: vi.fn(), duplicate: vi.fn(), saveDraft: vi.fn(), draft: vi.fn(), folders: vi.fn(), createFolder: vi.fn(), renameFolder: vi.fn(), deleteFolder: vi.fn() },
}
vi.stubGlobal('useResonans', () => api)
const { useShell } = await stubShell()
const { useCommentRights, useNewPageFolder, useOpenPage, usePagesChanged } = await import('~/composables/usePageActions')
const { useLeaveQuestion, useOverlayDirty, stayOnPage } = await import('~/composables/useLeaveGuard')
const PageMenu = (await import('./PageMenu.vue')).default
const PageDialogs = (await import('./PageDialogs.vue')).default
const FolderMenu = (await import('./FolderMenu.vue')).default
const FolderDialogs = (await import('./FolderDialogs.vue')).default
const BinDialog = (await import('./BinDialog.vue')).default
const NewDocumentDialog = (await import('./NewDocumentDialog.vue')).default

const pageRef = (i = 0, status: EditorStatus = 'draft') => ({ id: `d${i}`, type: 'page', title: album(i).title, slug: `s${i}`, status })
const TITLE = pageRef().title
/** The page open in the editor, played. */
const open = { id: () => 'd0', version: () => 7, folder: vi.fn((): string | undefined => undefined), dirty: vi.fn(() => false), save: vi.fn(async () => true), renamed: vi.fn(), release: vi.fn() }

const folder = (i: number, more: Partial<PageFolder> = {}): PageFolder => ({ id: `f${i}`, parentId: null, name: band(i).name, path: `f${i}`, pages: 0, published: 0, ...more })

let w: VueWrapper
let question: ReturnType<typeof useLeaveQuestion>
function make({ of = pageRef(), opened = false, single = false, on = undefined as PageFolder | undefined } = {}) {
  w = mount(defineComponent({
    setup() {
      question = useLeaveQuestion()
      if (opened) useOpenPage(open)
      return () => [h(PageMenu, { page: of, single }), on && h(FolderMenu, { folder: on }), h(PageDialogs), h(FolderDialogs), h(BinDialog), h(NewDocumentDialog)]
    },
  }), { attachTo: document.body, global: { plugins: [plugins], stubs: { transition: true } } })
}
const dialog = (title?: string) => [...document.querySelectorAll<HTMLElement>('[role="dialog"], [role="alertdialog"]')].find((d) => !title || d.textContent!.includes(title))
const button = (name: string, within: ParentNode = document) =>
  [...within.querySelectorAll('button')].find((b) => (b.getAttribute('aria-label') ?? b.textContent!.trim()) === name)
async function press(name: string, within?: ParentNode) {
  button(name, within)!.click()
  await flushPromises()
}
async function type(value: string) {
  const input = dialog()!.querySelector('input')!
  input.value = value
  input.dispatchEvent(new Event('input'))
  await flushPromises()
}
const items = async (menu = `Actions for ${TITLE}`) => {
  await press(menu)
  return [...document.querySelectorAll('[role="menuitem"]')].map((x) => x.textContent!.trim())
}
async function choose(name: string, menu?: string) {
  await items(menu)
  ;[...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].find((x) => x.textContent!.trim() === name)!.click()
  await flushPromises()
}

beforeEach(() => {
  resetNuxt()
  toasts.length = 0
  role.value = 'publisher'
  info.value = { binRetentionDays: 30 }
  vi.resetAllMocks()
  Object.values(api.editor).forEach((f) => f.mockResolvedValue({ id: 'copy', type: 'page' }))
  api.editor.folders.mockResolvedValue([])
  api.schema.mockResolvedValue({ docTypes: [page, release, { type: 'settings', fields: [], singleton: true }], blocks: [] })
  api.createDocument.mockResolvedValue({ id: 'n1', type: 'release' })
  api.restoreDocument.mockResolvedValue({ id: 'd0', type: 'page' })
  api.listDeletedDocuments.mockResolvedValue([])
  open.dirty.mockReturnValue(false)
  open.save.mockResolvedValue(true)
  navigateTo.mockImplementation(async () => undefined)
  stayOnPage()
})
afterEach(() => w.unmount())

describe('the menu offers what the role allows', () => {
  it.each<[string, EditorStatus, string[]]>([
    ['editor', 'draft', ['Rename', 'Move to folder', 'Duplicate', 'Move to Bin']],
    ['editor', 'published', ['Rename', 'Move to folder', 'Duplicate']],
    ['editor', 'changed', ['Rename', 'Move to folder', 'Duplicate']],
    ['publisher', 'published', ['Rename', 'Move to folder', 'Duplicate', 'Move to Bin']],
  ])('US-R125 AC-3: %s, a %s page', async (as, status, offered) => {
    role.value = as
    make({ of: pageRef(0, status) })
    expect(await items()).toEqual(offered)
  })

  it('has nothing for a Viewer, and no other title or copy for the one page of its type', async () => {
    role.value = 'viewer'
    make()
    expect(w.find('[aria-haspopup="menu"]').exists()).toBe(false)
    w.unmount()
    role.value = 'editor'
    make({ single: true })
    expect(await items()).toEqual(['Move to Bin'])
  })
})

describe('rename (US-R126 AC-5)', () => {
  it('sends the new title, with the version of the open page, and gives it to the editor', async () => {
    const saved = { id: 'd0', title: band(0).name }
    api.editor.rename.mockResolvedValue(saved)
    make({ opened: true })
    await choose('Rename')
    expect(dialog()!.querySelector('input')!.value).toBe(TITLE)
    expect(dialog()!.textContent).toContain('The address of the page stays the same.')
    await type('  ')
    expect(button('Rename', dialog())!.disabled).toBe(true)
    await type(band(0).name)
    await press('Rename', dialog())
    expect(api.editor.rename).toHaveBeenCalledWith('d0', band(0).name, 7)
    expect(open.renamed).toHaveBeenCalledWith(saved)
    expect(usePagesChanged().value).toBe(1)
    expect(track).toHaveBeenCalledWith('document.renamed', { type: 'page' })
    expect(dialog()).toBeUndefined()
  })

  it('leaves the open page alone when it is another, and keeps the dialog when it fails', async () => {
    api.editor.rename.mockRejectedValueOnce({ statusCode: 422, data: { code: 'title_field', error: 'x', field: 'year' } })
    make({ of: { ...pageRef(), id: 'd9' }, opened: true })
    await choose('Rename')
    await type(band(0).name)
    await press('Rename', dialog())
    expect(dialog()!.querySelector('[role="alert"]')!.textContent).toContain('The title comes from the field year.')
    expect(dialog()!.querySelector('input')!.value).toBe(band(0).name)
    await press('Rename', dialog())
    expect(api.editor.rename).toHaveBeenLastCalledWith('d9', band(0).name, undefined)
    expect(open.renamed).not.toHaveBeenCalled()
  })
})

describe('move to a folder (US-R126 AC-3, US-R123 AC-5)', () => {
  const folders = [folder(1), folder(2, { parentId: 'f1', path: 'f1/f2' })]
  const field = () => dialog()!.querySelector('select')!
  async function pick(value: string) {
    field().value = value
    field().dispatchEvent(new Event('change'))
    await flushPromises()
  }
  beforeEach(() => api.editor.folders.mockResolvedValue(folders))

  it('asks which one, moves it with the version of the open page, and gives it to the editor', async () => {
    const saved = { id: 'd0', folderId: 'f2', slug: 'f1/f2/s0' }
    api.editor.saveDraft.mockResolvedValue(saved)
    make({ of: { ...pageRef(0, 'published'), folderId: 'f1' } as ReturnType<typeof pageRef>, opened: true })
    await choose('Move to folder')
    expect(dialog()!.textContent).toContain('Visitors get the new one when the page is published.')
    expect([...field().options].map((o) => o.text)).toEqual(expect.arrayContaining(['No folder', band(1).name, `${band(1).name} / ${band(2).name}`]))
    expect(field().value).toBe('f1')
    expect(button('Move', dialog())!.disabled).toBe(true)
    await pick('f2')
    await press('Move', dialog())
    expect(api.editor.saveDraft).toHaveBeenCalledWith('d0', { folderId: 'f2', baseVersion: 7 })
    expect(open.renamed).toHaveBeenCalledWith(saved)
    expect(usePagesChanged().value).toBe(1)
    expect(dialog()).toBeUndefined()
  })

  it('takes a page out of its folder, and says why it was not moved', async () => {
    api.editor.saveDraft.mockRejectedValueOnce({ statusCode: 409, data: { code: 'slug_taken', error: `That slug is used by ${band(3).name}`, title: band(3).name } })
    make({ of: { ...pageRef(), folderId: 'f1' } as ReturnType<typeof pageRef> })
    await choose('Move to folder')
    await pick('')
    await press('Move', dialog())
    expect(dialog()!.querySelector('[role="alert"]')!.textContent).toContain(band(3).name)
    expect(api.editor.saveDraft).toHaveBeenCalledWith('d0', { folderId: null, baseVersion: undefined })
  })
})

describe('a folder\'s menu (US-R110 AC-12, US-R126)', () => {
  const [top, below, deep] = [folder(1, { published: 2, pages: 3 }), folder(2, { parentId: 'f1', path: 'f1/f2', published: 1, pages: 1 }), folder(3, { parentId: 'f2', path: 'f1/f2/f3' })]
  const menu = (f: PageFolder) => `Actions for the folder ${f.name}`
  beforeEach(async () => {
    api.editor.folders.mockResolvedValue([top, below, deep])
    const { usePageFolders } = await import('~/composables/usePageFolders')
    await usePageFolders().load()
  })

  it('AC-1: a folder in the folder, but not below the third level', async () => {
    make({ on: deep })
    expect(await items(menu(deep))).toEqual(['New page here', 'Rename', 'Delete'])
    w.unmount()
    api.editor.createFolder.mockResolvedValue({ ...folder(4), parentId: 'f1' })
    make({ on: top })
    await choose('New folder', menu(top))
    expect(dialog()!.textContent).toContain(`In the folder ${top.name}`)
    expect(button('Create', dialog())!.disabled).toBe(true)
    await type(` ${band(4).name} `)
    await press('Create', dialog())
    expect(api.editor.createFolder).toHaveBeenCalledWith(band(4).name, 'f1')
    expect(useNewPageFolder().target.value).toBe('f4')
    expect(usePagesChanged().value).toBe(1)
    expect(dialog()).toBeUndefined()
  })

  it('US-R111 AC-8: New page here asks with the folder chosen, and makes the page in it', async () => {
    make({ on: below })
    await choose('New page here', menu(below))
    const fields = [...dialog()!.querySelectorAll('select')]
    expect(fields[1]!.value).toBe('f2')
    expect(fields[1]!.selectedOptions[0]!.text).toBe(`${top.name} / ${below.name}`)
    await type(TITLE)
    fields[0]!.value = 'page'
    fields[0]!.dispatchEvent(new Event('change'))
    await flushPromises()
    await press('Create', dialog())
    expect(api.createDocument).toHaveBeenCalledWith({ type: 'page', title: TITLE, folderId: 'f2' })
  })

  it('US-R111 AC-8: else the folder of the open page is where a new page goes', () => {
    open.folder.mockReturnValue('f1')
    make({ opened: true })
    expect(useNewPageFolder().target.value).toBe('f1')
  })

  it('AC-2: rename says first how many published pages keep their address, with those below', async () => {
    make({ on: top })
    await choose('Rename', menu(top))
    expect(dialog()!.querySelector('input')!.value).toBe(top.name)
    expect(dialog()!.textContent).toContain('Published pages that keep their old address until they are published again: 3')
    await type(band(5).name)
    await press('Rename', dialog())
    expect(api.editor.renameFolder).toHaveBeenCalledWith('f1', band(5).name)
    expect(usePagesChanged().value).toBe(1)
  })

  it('AC-2: rename gives the open page its new address, but not when someone else saved it', async () => {
    make({ on: top, opened: true })
    for (const [version, times] of [[8, 0], [7, 1]] as const) {
      api.editor.draft.mockResolvedValue({ id: 'd0', version })
      await choose('Rename', menu(top))
      await press('Rename', dialog())
      expect(open.renamed).toHaveBeenCalledTimes(times)
    }
  })

  it('AC-2: names the page that has one of the addresses, and stays', async () => {
    api.editor.renameFolder.mockRejectedValue({ statusCode: 409, data: { code: 'slug_taken', error: `That slug is used by ${TITLE}`, title: TITLE } })
    make({ on: top })
    await choose('Rename', menu(top))
    await press('Rename', dialog())
    expect(dialog()!.querySelector('[role="alert"]')!.textContent).toContain(TITLE)
  })

  it('AC-7: a folder that holds anything is not deleted, and says how much', async () => {
    make({ on: top })
    await choose('Delete', menu(top))
    expect(dialog()!.textContent).toContain('Pages in it: 3. Folders in it: 1.')
    expect(button('Delete', dialog())).toBeUndefined()
    await press('Close', dialog())
    expect(api.editor.deleteFolder).not.toHaveBeenCalled()
  })

  it('AC-2: an empty one is deleted, after a question', async () => {
    make({ on: deep })
    await choose('Delete', menu(deep))
    expect(dialog()!.textContent).toContain(`Delete the folder ${deep.name}?`)
    await press('Delete', dialog())
    expect(api.editor.deleteFolder).toHaveBeenCalledWith('f3')
    expect(dialog()).toBeUndefined()
  })

  it('AC-7: says what it holds when someone put a page in it meanwhile', async () => {
    api.editor.deleteFolder.mockRejectedValue({ statusCode: 409, data: { code: 'folder_not_empty', error: 'the folder is not empty', pages: 1, folders: 0 } })
    make({ on: deep })
    await choose('Delete', menu(deep))
    await press('Delete', dialog())
    expect(dialog()!.textContent).toContain('Pages in it: 1. Folders in it: 0.')
  })
})

describe('duplicate (US-R126 AC-4)', () => {
  it('makes "<title> copy" and opens it', async () => {
    make()
    await choose('Duplicate')
    expect(api.editor.duplicate).toHaveBeenCalledWith('d0', `${TITLE} copy`)
    expect(navigateTo).toHaveBeenCalledWith('/page/copy')
    expect(track).toHaveBeenCalledWith('document.duplicated', { type: 'page' })
    expect(usePagesChanged().value).toBe(1)
  })

  it('saves what is not saved in the open page first, and says so', async () => {
    open.dirty.mockReturnValue(true)
    make({ opened: true })
    await choose('Duplicate')
    expect(open.save.mock.invocationCallOrder[0]).toBeLessThan(api.editor.duplicate.mock.invocationCallOrder[0]!)
    expect(toasts[0]!.text).toContain('saved as a draft')
  })

  it('makes no copy when that could not be saved, or the person stays', async () => {
    open.dirty.mockReturnValue(true)
    open.save.mockResolvedValue(false)
    make({ opened: true })
    await choose('Duplicate')
    w.unmount()
    // Another page's copy would take them away from what they typed.
    make({ of: { ...pageRef(), id: 'd9' }, opened: true })
    useOverlayDirty().value = true
    await choose('Duplicate')
    expect(question.asking.value).toBe('page')
    question.settle(false)
    await flushPromises()
    expect(api.editor.duplicate).not.toHaveBeenCalled()
    expect(navigateTo).not.toHaveBeenCalled()
  })

  it('says when it failed', async () => {
    api.editor.duplicate.mockRejectedValue({ statusCode: 500 })
    make()
    await choose('Duplicate')
    expect(toasts).toEqual([{ text: expect.stringContaining('Could not duplicate'), error: true }])
  })
})

describe('to the Bin and back (US-R125)', () => {
  it('AC-4: asks by name, moves it, and Undo brings it back', async () => {
    make({ of: pageRef(0, 'published'), opened: true })
    await choose('Move to Bin')
    expect(dialog()!.textContent).toContain(`Move ${TITLE} to the Bin?`)
    expect(dialog()!.textContent).toContain('It leaves your site at once.')
    await press('Cancel', dialog())
    expect(api.deleteDocument).not.toHaveBeenCalled()

    await choose('Move to Bin')
    await press('Move to Bin', dialog())
    expect(api.deleteDocument).toHaveBeenCalledWith('d0')
    // The page was open: it is left without a question.
    expect(open.release).toHaveBeenCalled()
    expect(navigateTo).toHaveBeenCalledWith('/content')
    expect(toasts[0]!.text).toBe('Moved to the Bin')
    toasts[0]!.undo!()
    await flushPromises()
    expect(api.restoreDocument).toHaveBeenCalledWith('d0', undefined)
    expect(navigateTo).toHaveBeenLastCalledWith('/page/d0')
    expect(toasts[1]!.text).toBe('Restored as a draft')
    expect(usePagesChanged().value).toBe(2)
  })

  it('says that unsaved changes go with the open page', async () => {
    open.dirty.mockReturnValue(true)
    make({ opened: true })
    await choose('Move to Bin')
    expect(dialog()!.textContent).toContain('Your unsaved changes will be lost.')
  })

  it('AC-3: says why when someone published it a moment before', async () => {
    api.deleteDocument.mockRejectedValue({ statusCode: 403 })
    make()
    await choose('Move to Bin')
    await press('Move to Bin', dialog())
    expect(dialog()!.querySelector('[role="alert"]')!.textContent).toContain('You do not have permission')
    expect(toasts).toEqual([])
  })
})

describe('the Bin (US-R125)', () => {
  const binned = (i: number, more = {}) => ({ ...pageRef(i), body: {}, deletedAt: `2026-12-0${i + 1}T10:00:00Z`, ...more })
  const rows = () => [...document.querySelectorAll('.bin__row')]
  async function openBin() {
    make()
    useShell().openDialog('bin')
    await flushPromises()
  }

  it('AC-5: lists what was deleted, newest first, with its type and how long it stays', async () => {
    api.listDeletedDocuments.mockResolvedValue([binned(0), binned(1, { body: { headline: band(0).name } })])
    await openBin()
    expect(rows().map((r) => r.querySelector('strong')!.textContent)).toEqual([band(0).name, TITLE])
    expect(rows()[1]!.textContent).toMatch(/Page · Deleted .*2026/)
    expect(dialog()!.textContent).toContain('Pages here are deleted for good after 30 days.')
    info.value = { binRetentionDays: 0 }
    await flushPromises()
    expect(dialog()!.textContent).toContain('Pages stay here until someone deletes them for good.')
  })

  it('AC-8: says when it is empty, and when it could not be read', async () => {
    api.listDeletedDocuments.mockRejectedValueOnce(new Error('down'))
    await openBin()
    expect(dialog()!.textContent).toContain('Could not load the Bin')
    await press('Retry')
    expect(dialog()!.textContent).toContain('The Bin is empty')
  })

  it('AC-7: asks for another address when its own is taken, with a free one in the field', async () => {
    api.listDeletedDocuments.mockResolvedValueOnce([binned(0)])
    api.restoreDocument.mockRejectedValueOnce({ statusCode: 409, data: { code: 'slug_taken', error: 'That slug is used by x', free: 's0-2' } })
      .mockRejectedValueOnce({ statusCode: 409, data: { code: 'slug_taken', error: 'That slug is used by y', free: 's0-3' } })
    await openBin()
    await press(`Restore ${TITLE}`)
    const ask = dialog('Choose a new address.')!
    expect(ask.querySelector('input')!.value).toBe('s0-2')
    expect(ask.querySelector('input')!.getAttribute('aria-invalid')).not.toBe('true')
    await press('Restore', ask)
    expect(api.restoreDocument).toHaveBeenLastCalledWith('d0', 's0-2')
    // Taken as well by now: said at the field, with the next free one.
    expect(ask.querySelector('input')!.getAttribute('aria-invalid')).toBe('true')
    await press('Restore', ask)
    expect(api.restoreDocument).toHaveBeenLastCalledWith('d0', 's0-3')
    expect(dialog('Choose a new address.')).toBeUndefined()
    expect(rows()).toHaveLength(0)
    expect(track).toHaveBeenCalledWith('document.restored', { type: 'page' })
  })

  it('AC-7: keeps the folder of the address that is asked for', async () => {
    api.listDeletedDocuments.mockResolvedValueOnce([binned(0)])
    api.restoreDocument.mockRejectedValueOnce({ statusCode: 409, data: { code: 'slug_taken', error: 'That slug is used by x', free: 'f1/s0-2' } })
    await openBin()
    await press(`Restore ${TITLE}`)
    const ask = dialog('Choose a new address.')!
    expect(ask.querySelector('input')!.value).toBe('s0-2')
    expect(ask.textContent).toContain('In the folder f1/')
    await press('Restore', ask)
    expect(api.restoreDocument).toHaveBeenLastCalledWith('d0', 'f1/s0-2')
  })

  it('says when a restore failed', async () => {
    api.listDeletedDocuments.mockResolvedValue([binned(0)])
    api.restoreDocument.mockRejectedValue({ statusCode: 500 })
    await openBin()
    await press(`Restore ${TITLE}`)
    expect(toasts).toEqual([{ text: expect.stringContaining('Could not restore'), error: true }])
    expect(rows()).toHaveLength(1)
  })

  it('AC-6: a Publisher deletes for good after a question; an Editor only restores', async () => {
    api.listDeletedDocuments.mockResolvedValueOnce([binned(0)])
    await openBin()
    await press(`Delete for good: ${TITLE}`)
    const ask = dialog(`Delete ${TITLE} for good?`)!
    expect(ask.textContent).toContain('This cannot be undone.')
    await press('Delete for good', ask)
    expect(api.purgeDocument).toHaveBeenCalledWith('d0')
    expect(track).toHaveBeenCalledWith('document.purged', { type: 'page' })
    expect(rows()).toHaveLength(0)
    w.unmount()

    role.value = 'editor'
    api.listDeletedDocuments.mockResolvedValue([binned(0)])
    await openBin()
    expect(button(`Restore ${TITLE}`)).toBeDefined()
    expect(button(`Delete for good: ${TITLE}`)).toBeUndefined()
  })
})

describe('New document (US-R111)', () => {
  async function openNew() {
    make()
    useShell().openDialog('new-document')
    await flushPromises()
  }
  const select = () => dialog()!.querySelector('select')!
  async function pick(value: string) {
    select().value = value
    select().dispatchEvent(new Event('change'))
    await flushPromises()
  }

  it('AC-1, AC-3, AC-4: asks for a title and a type, and opens the draft', async () => {
    await openNew()
    // Not the type with one page of its own: that is in Global settings.
    expect([...select().options].map((o) => o.text)).toEqual(['Choose a type', 'Page', 'Release'])
    expect(button('Create')!.disabled).toBe(true)
    await type(TITLE)
    expect(button('Create')!.disabled).toBe(true)
    await pick('release')
    await press('Create')
    // No slug: the server makes it (AC-7).
    expect(api.createDocument).toHaveBeenCalledWith({ type: 'release', title: TITLE, folderId: null })
    expect(navigateTo).toHaveBeenCalledWith('/release/n1')
    expect(track).toHaveBeenCalledWith('document.created', { type: 'release' })
    expect(dialog()).toBeUndefined()
  })

  it('AC-9: has the type chosen already when there is only one', async () => {
    api.schema.mockResolvedValue({ docTypes: [release], blocks: [] })
    await openNew()
    expect(select().value).toBe('release')
  })

  it("US-R310: has the project's default type chosen, which can be changed", async () => {
    api.documentSettings.mockResolvedValueOnce({ defaultType: 'release', specialSlugs: false })
    await openNew()
    expect(select().value).toBe('release')
    await type(TITLE)
    await pick('page')
    await press('Create')
    expect(api.createDocument).toHaveBeenCalledWith(expect.objectContaining({ type: 'page' }))
  })

  it('US-R310: chooses none when the default is no longer a type, or cannot be read', async () => {
    api.documentSettings.mockResolvedValueOnce({ defaultType: 'gone', specialSlugs: false })
    await openNew()
    expect(select().value).toBe('')
    await press('Cancel')
    api.documentSettings.mockRejectedValueOnce(new Error('down'))
    await openNew()
    expect(select().value).toBe('')
    await press('Cancel')
  })

  it('AC-5: Cancel closes it and makes nothing', async () => {
    await openNew()
    await type(TITLE)
    await press('Cancel')
    expect(dialog()).toBeUndefined()
    expect(api.createDocument).not.toHaveBeenCalled()
  })

  it.each([['admin', 'Add a content type in Components first.'], ['editor', 'Ask an administrator of the project to add one.']])('AC-6: with no content types, tells an %s what to do', async (as, text) => {
    role.value = as
    api.schema.mockResolvedValue({ docTypes: [], blocks: [] })
    await openNew()
    expect(dialog()!.textContent).toContain('This project has no content types yet')
    expect(dialog()!.textContent).toContain(text)
    expect(button('Create')).toBeUndefined()
    expect(!!button('Open Components')).toBe(as === 'admin')
    if (as === 'admin') {
      await press('Open Components')
      expect(useShell().overlay.value).toBe('components')
    }
  })

  it('AC-10: stays with the text and says why when it fails', async () => {
    api.createDocument.mockRejectedValue({ statusCode: 500 })
    await openNew()
    await type(TITLE)
    await pick('page')
    await press('Create')
    expect(dialog()!.querySelector('[role="alert"]')!.textContent).toContain('Could not create')
    expect(dialog()!.querySelector('input')!.value).toBe(TITLE)
    expect(navigateTo).not.toHaveBeenCalled()
  })

  it('makes nothing when the person stays with what is not saved', async () => {
    await openNew()
    await type(TITLE)
    await pick('page')
    useOverlayDirty().value = true
    await press('Create')
    question.settle(false)
    await flushPromises()
    expect(api.createDocument).not.toHaveBeenCalled()
    expect(dialog()!.querySelector('input')!.value).toBe(TITLE)
  })

  it('reads the types again when that failed', async () => {
    api.schema.mockRejectedValueOnce(new Error('down'))
    await openNew()
    expect(dialog()!.textContent).toContain('Could not load the content types')
    await press('Retry')
    expect(select().options).toHaveLength(3)
  })
})

it('offers a comment\'s author, an Editor and an Admin what each may do to it (US-R128 AC-6, AC-7, AC-9)', () => {
  const by = (author: string) => ({ author }) as Comment
  const may = (as: string, c: Comment) => {
    role.value = as
    const r = useCommentRights()
    return [r.edit(c), r.delete(c), r.resolve(c)]
  }
  for (const as of ['viewer', 'editor', 'publisher', 'admin']) expect(may(as, by('u1'))).toEqual([true, true, true])
  expect(may('viewer', by('u2'))).toEqual([false, false, false])
  expect(may('editor', by('u2'))).toEqual([false, false, true])
  expect(may('publisher', by('u2'))).toEqual([false, false, true])
  expect(may('admin', by('u2'))).toEqual([false, true, true])
  // A comment whose author has been erased is nobody's.
  expect(may('viewer', by(''))).toEqual([false, false, false])
})
