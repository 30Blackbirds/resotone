// The shell's windows: ⌘K (US-R103, US-R104), the overlay (US-R101), the
// shortcuts (US-R106), the API reference (US-R161) and the create dialogs
// (US-R102). GTModal teleports to <body>, so these read the document.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { answer, clearRequests, dialogText, field, manageComponents, press, refuse, stubManage, type, writes } from '~/test/manage'
import { navigateTo, plugins, resetNuxt, route, stubNuxt, stubShell } from '~/test/nuxt'
import type { TreeItem } from '~/utils/editor/types'
import type { ExamplePage } from '~/utils/gettingStarted'
import type { WorkspaceProject } from '~/utils/workspace'
import { album, band, organisation, person } from '../../../test/fake'

// Fake names from rockfaker (seed 42); ids, slugs and keys stay structural.
const DOC = album(0).title
const ORG = organisation(0).name
const ORG2 = organisation(1).name
const ORG3 = organisation(2).name
const P1 = band(0).name
const P3 = band(2).name
const P4 = band(3).name

vi.mock('~/components/shell/MediaSection.vue', () => ({ __esModule: true, default: defineComponent({ render: () => h('p', { class: 'body' }, 'the media page') }) }))
vi.mock('~/components/shell/ComponentsSection.vue', () => ({ __esModule: true, default: defineComponent({ render: () => h('p', { class: 'body' }, 'blocks') }) }))
vi.mock('~/components/shell/ListsSection.vue', () => ({ __esModule: true, default: defineComponent({ render: () => h('p', { class: 'body' }, 'lists') }) }))
vi.mock('~/components/shell/TagsSection.vue', () => ({ __esModule: true, default: defineComponent({ render: () => h('p', { class: 'body' }, 'tags') }) }))
vi.mock('~/components/shell/ActivitySection.vue', () => ({ __esModule: true, default: defineComponent({ render: () => h('p', { class: 'body' }, 'activity') }) }))
vi.mock('~/components/shell/GlobalSection.vue', () => ({ __esModule: true, default: defineComponent({ render: () => h('p', { class: 'body' }, 'global') }) }))
vi.mock('~/components/shell/SettingsSection.vue', () => ({ __esModule: true, default: defineComponent({ render: () => h('p', { class: 'body' }, 'settings') }) }))

// jsdom lays nothing out, so it has no scrolling.
Element.prototype.scrollIntoView = vi.fn()
stubNuxt()
const bandSite: WorkspaceProject = { id: 'p1', name: P1, orgId: 'o1', role: 'admin' }
const projectOpen = ref(true)
const project = ref<WorkspaceProject | null>(bandSite)
const loadMe = vi.fn(async () => {})
const chooseLanguage = vi.fn(async (_code: string) => {})
const openProject = vi.fn(async () => {})
const switchOrg = vi.fn(async () => {})
const endAccess = vi.fn(async (act: () => Promise<unknown>) => {
  await act()
  return true
})
const org = ref<{ id: string; name: string; projects: WorkspaceProject[]; needsSecondStep?: boolean }>({ id: 'o1', name: ORG, projects: [bandSite] })
const me = ref<{ secondStep?: string } | null>(null)
vi.stubGlobal('useWorkspace', () => ({
  me,
  projectOpen,
  project,
  role: ref('admin'),
  canCreateOrg: ref(true),
  canCreateProject: ref(true),
  org,
  orgs: ref([
    { id: 'o1', name: ORG, projects: [bandSite, { ...bandSite, id: 'p8', name: band(5).name, copying: { from: 'p1', percent: 1 } }] },
    { id: 'o2', name: ORG2, projects: [{ id: 'p3', name: P3, orgId: 'o2', role: 'editor' }] },
  ]),
  loadMe,
  chooseLanguage,
  openProject,
  switchOrg,
  endAccess,
}))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true), kind: ref('sso'), stepAsked: ref(false) }))
vi.stubGlobal('useSecondStep', (await import('~/composables/useSecondStep')).useSecondStep)
const treePage: TreeItem = { id: 'd1', type: 'page', slug: 'home', title: DOC, status: 'published', updatedAt: '' }
const api = {
  editor: { tree: vi.fn(async (): Promise<TreeItem[]> => [treePage]) },
  createProject: vi.fn(async () => ({ id: 'new', name: P4, orgId: 'o1' })),
  createOrganisation: vi.fn(async () => ({ id: 'o9', name: ORG3 })),
  createInvitation: vi.fn(),
  examplePage: vi.fn(async (): Promise<ExamplePage> => ({ page: { id: 'd1', type: 'page', title: DOC, slug: 'home' }, locale: 'en' })),
}
await stubManage(api)
const installation = {
  info: ref({ name: 'Resotone', version: '1', publicUrl: 'https://cms.example.com/', defaultLocale: 'da', links: {} }),
  failed: ref(false),
}
vi.stubGlobal('useInstallation', () => installation)
const { errorStatus } = await import('~/utils/shell')
vi.stubGlobal('errorStatus', errorStatus)

const { useMediaOverlay } = await import('~/composables/useMediaOverlay')
vi.stubGlobal('useMediaOverlay', useMediaOverlay)
const { useShell, useEditorCommands, IN_OVERLAY } = await stubShell()
const components = {
  ...(await manageComponents()),
  InvitationsPassOn: (await import('~/components/invitations/PassOn.vue')).default,
  ShellSecondStepNotice: (await import('./SecondStepNotice.vue')).default,
  ShellStatusLamp: (await import('./StatusLamp.vue')).default,
}
const mountIt = async (path: string, props: Record<string, unknown> = {}) => {
  const C = (await import(/* @vite-ignore */ path)).default
  const w = mount(C, { props, global: { plugins: [plugins], components }, attachTo: document.body })
  return w
}
const $ = (sel: string) => document.body.querySelector<HTMLElement>(sel)
const $$ = (sel: string) => Array.from(document.body.querySelectorAll<HTMLElement>(sel))
const tick = async () => {
  await flushPromises()
  await new Promise((r) => requestAnimationFrame(() => r(null)))
}

beforeEach(() => {
  resetNuxt()
  document.body.innerHTML = ''
  projectOpen.value = true
  project.value = bandSite
  org.value = { id: 'o1', name: ORG, projects: [bandSite] }
  me.value = null
  api.editor.tree.mockClear()
  api.createProject.mockReset().mockResolvedValue({ id: 'new', name: P4, orgId: 'o1' })
  clearRequests()
  answer('GET /api/v1/organisations/o1/contacts', { contacts: [] })
  switchOrg.mockClear()
  endAccess.mockClear()
  api.createInvitation.mockReset().mockResolvedValue({ mailed: true })
  api.createOrganisation.mockReset().mockResolvedValue({ id: 'o9', name: ORG3 })
  loadMe.mockClear()
  openProject.mockClear()
  switchOrg.mockClear()
})

describe('⌘K', () => {
  async function openPalette() {
    const w = await mountIt('./CommandPalette.vue')
    useShell().palette.value = true
    await tick()
    return w
  }
  const rows = () =>
    $$('[role="option"]').map((o) =>
      Array.from(o.querySelectorAll('.gt-command-palette__title, .gt-command-palette__detail, .rz-lamp'))
        .map((s) => s.textContent?.trim())
        .filter(Boolean)
        .join(' '),
    )
  const input = () => $('input[role="combobox"]') as HTMLInputElement
  const type = async (v: string) => {
    input().value = v
    input().dispatchEvent(new Event('input'))
    await tick()
  }
  const press = async (key: string) => {
    input().dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
    await tick()
  }

  it('opens titled "Go to" with the cursor in the box, the groups in order', async () => {
    const w = await openPalette()
    expect($('.gt-modal__title')?.textContent).toBe('Go to')
    expect(document.activeElement).toBe(input())
    expect($$('.gt-command-palette__group-label').map((l) => l.textContent)).toEqual(['Pages', 'Go to', 'Projects', 'Actions'])
    expect(rows()[0]).toBe(`${DOC} home Published`)
    expect(rows()).toContain(`${P3} ${ORG2}`)
    expect(rows()).not.toContain(`${P1} ${ORG}`)
    w.unmount()
  })

  it('US-R136 AC-1: shows the lamp of the page tree', async () => {
    api.editor.tree.mockResolvedValueOnce([
      { ...treePage, status: 'draft' }, { ...treePage, id: 'd2', status: 'changed' }, { ...treePage, id: 'd3', scheduledAt: '2027-01-15T08:00:00Z' },
    ])
    const w = await openPalette()
    expect(rows().slice(0, 3)).toEqual([`${DOC} home Draft`, `${DOC} home Changed`, `${DOC} home Scheduled`])
    w.unmount()
  })

  it('filters, says when nothing matches, and moves with wrap', async () => {
    const w = await openPalette()
    await type('MEDIA')
    expect(rows()).toEqual(['Media', 'Upload media'])
    await type('zzz')
    expect(rows()).toEqual([])
    expect($('.gt-command-palette__status')?.textContent?.trim()).toBe('Nothing found')
    await type('')
    const n = rows().length
    await press('ArrowUp')
    expect($$('[role="option"]')[n - 1]?.getAttribute('aria-selected')).toBe('true')
    expect(input().getAttribute('aria-activedescendant')).toBe($$('[role="option"]')[n - 1]?.id)
    await press('ArrowDown')
    expect($$('[role="option"]')[0]?.getAttribute('aria-selected')).toBe('true')
    w.unmount()
  })

  it('offers Publish this page only while the page is on screen', async () => {
    const Editor = defineComponent({ setup: () => (useEditorCommands().register({ publish: vi.fn() }), () => null) })
    const editors = [mount(Editor), mount(Editor, { global: { provide: { [IN_OVERLAY as symbol]: true } } })]
    const w = await openPalette()
    expect(rows()).toContain('Publish this page')
    route.query = { overlay: 'global' }
    await tick()
    expect(rows()).not.toContain('Publish this page')
    for (const e of editors) e.unmount()
    w.unmount()
  })

  it('opens the selected row on Enter', async () => {
    const w = await openPalette()
    await type('lists')
    await press('Enter')
    expect(route.query.overlay).toBe('lists')
    expect(useShell().palette.value).toBe(false)
    w.unmount()
  })

  it('opens a row on a click, selecting it on hover', async () => {
    const w = await openPalette()
    await type(P3.toLowerCase())
    const opt = $$('[role="option"]')[0]!
    opt.dispatchEvent(new MouseEvent('mousemove'))
    opt.click()
    await tick()
    expect(openProject).toHaveBeenCalledWith(expect.objectContaining({ id: 'p3' }))
    w.unmount()
  })

  it('still offers the rest when the pages cannot be listed', async () => {
    api.editor.tree.mockRejectedValueOnce(new Error('down'))
    const w = await openPalette()
    expect($('.gt-command-palette__status')?.textContent?.trim()).toBe('Search is not available, try again')
    expect(rows()).toContain('Media')
    w.unmount()
  })

  it('says that it searches while the pages are read, with the rest usable (US-R103 AC-12)', async () => {
    let answerIt = () => {}
    api.editor.tree.mockImplementationOnce(() => new Promise((r) => (answerIt = () => r([treePage]))))
    const w = await openPalette()
    expect($('.gt-command-palette__status')?.textContent?.trim()).toBe('Searching…')
    expect(rows()).toContain('Media')
    answerIt()
    await tick()
    expect(rows()[0]).toBe(`${DOC} home Published`)
    w.unmount()
  })

  it('lists no pages or sections outside a project', async () => {
    projectOpen.value = false
    const w = await openPalette()
    expect(api.editor.tree).not.toHaveBeenCalled()
    expect($$('.gt-command-palette__group-label').map((l) => l.textContent)).toEqual(['Projects', 'Actions'])
    w.unmount()
  })
})

describe('the overlay', () => {
  it('opens titled "<section> over <page>", with the section inside', async () => {
    const w = await mountIt('./ShellOverlay.vue')
    useShell().pageTitle.value = DOC
    await useShell().openSection('media')
    await tick()
    expect($('.gt-modal__title')?.textContent).toBe(`Media over ${DOC}`)
    expect($('.rz-overlay .body')?.textContent).toBe('the media page')
    w.unmount()
  })

  it('names the page from its address when the page has no title', async () => {
    const w = await mountIt('./ShellOverlay.vue')
    route.path = '/content'
    await useShell().openSection('lists')
    await tick()
    expect($('.gt-modal__title')?.textContent).toBe('Lists over Content')
    w.unmount()
  })

  it('draws Global settings in its own section', async () => {
    const w = await mountIt('./ShellOverlay.vue')
    await useShell().openSection('global')
    await tick()
    expect($('.rz-overlay .body')?.textContent).toBe('global')
    w.unmount()
  })

  it('draws Lists and Tags in their own sections', async () => {
    const w = await mountIt('./ShellOverlay.vue')
    await useShell().openSection('tags')
    await tick()
    expect($('.rz-overlay .body')?.textContent).toBe('tags')
    await useShell().openSection('lists')
    await tick()
    expect($('.rz-overlay .body')?.textContent).toBe('lists')
    w.unmount()
  })

  it('closes with the close box', async () => {
    const w = await mountIt('./ShellOverlay.vue')
    await useShell().openSection('media')
    await tick()
    $('.gt-modal__close')!.click()
    await tick()
    expect(route.query.overlay).toBeUndefined()
    w.unmount()
  })

  it('asks before discarding unsaved changes, and Keep editing keeps it', async () => {
    const question = await mountIt('./LeaveDialog.vue')
    const w = await mountIt('./ShellOverlay.vue')
    const shell = useShell()
    await shell.openSection('settings')
    shell.overlayDirty.value = true
    await tick()
    $('.gt-modal__close')!.click()
    await tick()
    expect($$('.gt-modal__title').map((t) => t.textContent)).toContain('Discard unsaved changes?')
    const keep = $$('button').find((b) => b.textContent?.trim() === 'Keep editing')!
    keep.click()
    await tick()
    expect(route.query.overlay).toBe('settings')
    $('.gt-modal__close')!.click()
    await tick()
    $$('button').find((b) => b.textContent?.trim() === 'Discard')!.click()
    await tick()
    expect(route.query.overlay).toBeUndefined()
    question.unmount()
    w.unmount()
  })
})

describe('closing and focus (US-R101)', () => {
  /** A button of the page, as the menu bar's are, that has the focus. */
  const opener = () => {
    const b = document.body.appendChild(document.createElement('button'))
    b.focus()
    return b
  }
  const esc = async () => {
    ;(document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    await tick()
  }
  const titles = () => $$('.gt-modal__title').map((x) => x.textContent)

  it.each([
    ['Esc', esc],
    ['a click on the margin', async () => {
      for (const e of ['mousedown', 'mouseup', 'click']) $('.gt-modal')!.dispatchEvent(new MouseEvent(e, { bubbles: true }))
      await tick()
    }],
  ])('AC-3: %s closes it, over the same page', async (_, close) => {
    const w = await mountIt('./ShellOverlay.vue')
    await useShell().openSection('media')
    await tick()
    await close()
    expect(route.query.overlay).toBeUndefined()
    expect(route.path).toBe('/content')
    expect($('.rz-overlay')).toBeNull()
    w.unmount()
  })

  it('AC-5: Esc closes a dialog, then a menu, then the overlay', async () => {
    const w = await mountIt('./ShellOverlay.vue')
    const menu = await mountIt('./MenuButton.vue', { menuId: 'help', label: 'Help', items: [{ id: 'a', label: 'A' }] })
    const shortcuts = await mountIt('./ShortcutsDialog.vue')
    await useShell().openSection('media')
    await tick()
    menu.get('button').element.click()
    await tick()
    useShell().dialog.value = 'shortcuts'
    await tick()
    expect(titles()).toEqual(['Media over Content', 'Keyboard shortcuts'])
    await esc()
    expect(titles()).toEqual(['Media over Content'])
    expect(useShell().menu.value).toBe('help')
    menu.get<HTMLElement>('[role="menuitem"]').element.focus()
    await esc()
    expect(useShell().menu.value).toBeNull()
    expect(route.query.overlay).toBe('media')
    $('.gt-modal__close')!.focus()
    await esc()
    expect(route.query.overlay).toBeUndefined()
    for (const x of [shortcuts, menu, w]) x.unmount()
  })

  // Tab from the last thing in a window goes to its first, and Shift+Tab back.
  async function keepsFocus(dialog: HTMLElement) {
    const inside = [...dialog.querySelectorAll<HTMLElement>('button, a[href], input, [tabindex="0"]')]
    expect(dialog.contains(document.activeElement)).toBe(true)
    for (const [from, shiftKey] of [[inside.at(-1)!, false], [inside[0]!, true]] as const) {
      from.focus()
      from.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', shiftKey, bubbles: true, cancelable: true }))
      await tick()
      expect(dialog.contains(document.activeElement)).toBe(true)
    }
  }

  it('AC-6: the focus goes into the overlay, stays there, and returns to what opened it', async () => {
    const from = opener()
    const w = await mountIt('./ShellOverlay.vue')
    await useShell().openSection('media')
    await tick()
    await keepsFocus($('[role="dialog"]')!)
    await esc()
    expect(document.activeElement).toBe(from)
    w.unmount()
  })

  it('US-R105 AC-6: the focus is in the shortcuts dialog while it is open, and returns afterwards', async () => {
    const from = opener()
    const w = await mountIt('./ShortcutsDialog.vue')
    useShell().dialog.value = 'shortcuts'
    await tick()
    await keepsFocus($('[role="dialog"]')!)
    await esc()
    expect(useShell().dialog.value).toBeNull()
    expect(document.activeElement).toBe(from)
    w.unmount()
  })
})

describe('the language of the interface (US-R011)', () => {
  async function ask() {
    const w = await mountIt('./LanguageDialog.vue')
    useShell().dialog.value = 'language'
    await tick()
    return w
  }
  const choice = (code: string) => $(`input[type="radio"][value="${code}"]`) as HTMLInputElement
  const choose = async (code: string) => {
    choice(code).click()
    await tick()
  }

  it('AC-5: every language Studio has is offered by its own name, with the one in use chosen', async () => {
    const w = await ask()
    expect($$('input[type="radio"]').map((r) => r.closest('label')?.textContent?.trim())).toEqual(['English', 'Dansk'])
    expect(choice('en').checked).toBe(true)
    await choose('da')
    expect(chooseLanguage).toHaveBeenCalledWith('da')
    w.unmount()
  })

  it('AC-5: says so when the choice could not be saved', async () => {
    chooseLanguage.mockRejectedValueOnce(new Error('down'))
    const w = await ask()
    await choose('da')
    expect($('[role="alert"]')?.textContent).toContain('The language could not be saved. Try again.')
    w.unmount()
  })
})

describe('the question before unsaved changes are lost', () => {
  it('asks about the page when more than the window is left', async () => {
    const question = await mountIt('./LeaveDialog.vue')
    route.query = { overlay: 'settings' }
    useShell().overlayDirty.value = true
    void navigateTo('/account')
    await tick()
    expect($('.gt-modal__title')?.textContent).toBe('Leave without saving?')
    expect($('[role="dialog"]')?.textContent).toContain('Your unsaved changes will be lost.')
    $$('button').find((b) => b.textContent?.trim() === 'Stay')!.click()
    await tick()
    expect(route.path).toBe('/content')
    void navigateTo('/account')
    await tick()
    $$('button').find((b) => b.textContent?.trim() === 'Leave')!.click()
    await tick()
    expect(route.path).toBe('/account')
    question.unmount()
  })
})

describe('choosing files (US-R290)', () => {
  it('US-R101 AC-9: opens over the section it was asked from, which stays as it was', async () => {
    const question = await mountIt('./LeaveDialog.vue')
    const w = await mountIt('./ShellOverlay.vue')
    await useShell().openSection('global')
    useShell().overlayDirty.value = true
    await tick()
    const section = $('[data-section="global"] .body')
    const titles = () => $$('.gt-modal__title').map((x) => x.textContent)

    const asked = useMediaOverlay().open()
    await tick()
    expect(titles()).toEqual(['Global settings over Content', 'Media over Global settings'])
    const file = { id: 'a1', mime: 'image/png' } as never
    useMediaOverlay().choose([file])
    await tick()
    expect(await asked).toEqual([file])
    expect(titles()).toEqual(['Global settings over Content'])

    // Closed without a choice, by the close box of the window on top.
    const again = useMediaOverlay().open()
    await tick()
    $$('.gt-modal__close').at(-1)!.click()
    await tick()
    expect(await again).toBeNull()
    expect(titles()).toEqual(['Global settings over Content'])
    expect($('[data-section="global"] .body')).toBe(section)
    expect(useShell().overlayDirty.value).toBe(true)
    question.unmount()
    w.unmount()
  })

  it('opens Media for whoever asks, and closing it answers null', async () => {
    const w = await mountIt('./ShellOverlay.vue')
    const asked = useMediaOverlay().open({ kinds: ['image'] })
    await tick()
    expect(route.query.overlay).toBe('media')
    $('.gt-modal__close')!.click()
    await tick()
    expect(await asked).toBeNull()
    expect(useMediaOverlay().state.open).toBe(false)
    w.unmount()
  })

  it('closes Media once the files are chosen', async () => {
    const w = await mountIt('./ShellOverlay.vue')
    const asked = useMediaOverlay().open({ multiple: true })
    await tick()
    const file = { id: 'a1', mime: 'image/png' } as never
    useMediaOverlay().choose([file])
    await tick()
    expect(await asked).toEqual([file])
    expect(route.query.overlay).toBeUndefined()
    w.unmount()
  })

  it('cancels the choice when another section takes the window', async () => {
    const w = await mountIt('./ShellOverlay.vue')
    const asked = useMediaOverlay().open()
    await tick()
    await useShell().openSection('lists')
    await tick()
    expect(await asked).toBeNull()
    expect(route.query.overlay).toBe('lists')
    w.unmount()
  })
})

describe('the shortcuts', () => {
  it('lists the shortcuts with keycaps, and closes', async () => {
    const w = await mountIt('./ShortcutsDialog.vue')
    useShell().dialog.value = 'shortcuts'
    await tick()
    expect($$('.rz-keys tr')).toHaveLength(7)
    const first = $$('.rz-keys tr')[0]!
    expect(first.querySelector('td')?.textContent).toBe('Save')
    expect(Array.from(first.querySelectorAll('.gt-kbd__key')).map((k) => k.textContent)).toEqual(['Ctrl', 'S'])
    $$('button').find((b) => b.textContent?.trim() === 'Close')!.click()
    await tick()
    expect(useShell().dialog.value).toBeNull()
    w.unmount()
  })
})

describe('the API reference', () => {
  it("gives the project's id, the example, and the full reference", async () => {
    const w = await mountIt('./ApiReferenceDialog.vue')
    useShell().dialog.value = 'api'
    await tick()
    expect(document.body.textContent).toContain(`Delivery API for ${P1}. Read-only, with a key from Project settings.`)
    const code = $$('pre, code').map((c) => c.textContent).join('\n')
    expect(code).toContain('p1')
    // The project's default language, not the installation's (US-R161 AC-4).
    expect(code).toContain('https://cms.example.com/delivery/v1/page/home?locale=en')
    expect(document.body.textContent).toContain('Example: the home page')
    expect(document.body.textContent).not.toContain('Nothing is published yet')
    expect($('a[href="https://cms.example.com/docs/v1/"]')).not.toBeNull()
    w.unmount()
  })

  it('US-R161 AC-8: shows the page published first when there is no home page', async () => {
    api.examplePage.mockResolvedValueOnce({ page: { id: 'd2', type: 'post', title: DOC, slug: 'tours/first' }, locale: 'da' })
    const w = await mountIt('./ApiReferenceDialog.vue')
    useShell().dialog.value = 'api'
    await tick()
    expect($$('pre').map((c) => c.textContent).join()).toContain('/delivery/v1/post/tours/first?locale=da')
    expect(document.body.textContent).toContain(`Example: ${DOC}`)
    w.unmount()
  })

  it('US-R161 AC-8: says that nothing is published', async () => {
    api.examplePage.mockResolvedValueOnce({ page: null, locale: 'da' })
    const w = await mountIt('./ApiReferenceDialog.vue')
    useShell().dialog.value = 'api'
    await tick()
    expect($$('pre').map((c) => c.textContent).join()).toContain('/delivery/v1/page/home?locale=da')
    expect(document.body.textContent).toContain('Nothing is published yet, so this answers 404')
    w.unmount()
  })

  it('says when the example could not be read, and asks again the next time', async () => {
    api.examplePage.mockRejectedValueOnce(new Error('down'))
    const w = await mountIt('./ApiReferenceDialog.vue')
    useShell().dialog.value = 'api'
    await tick()
    expect(document.body.textContent).toContain('The example is not available right now.')
    useShell().dialog.value = null
    await tick()
    useShell().dialog.value = 'api'
    await tick()
    expect(document.body.textContent).not.toContain('The example is not available right now.')
    expect(document.body.textContent).toContain('Example: the home page')
    w.unmount()
  })

  it('opens only inside a project', async () => {
    project.value = null
    const w = await mountIt('./ApiReferenceDialog.vue')
    useShell().dialog.value = 'api'
    await tick()
    expect($('.gt-modal')).toBeNull()
    w.unmount()
  })
})

describe('the create dialogs', () => {
  const fill = async (v: string) => {
    const i = $('.gt-modal input') as HTMLInputElement
    i.value = v
    i.dispatchEvent(new Event('input'))
    await tick()
  }
  const submit = async () => {
    ;($('form') as HTMLFormElement).dispatchEvent(new Event('submit', { cancelable: true }))
    await tick()
  }

  it('opens Getting started over a new project, and not when the person stayed where they were (US-R300)', async () => {
    const w = await newProject()
    await submit()
    expect(route.query.overlay).toBeUndefined()
    openProject.mockImplementationOnce(async () => void (project.value = { ...bandSite, id: 'new' }))
    useShell().dialog.value = 'new-project'
    await tick()
    await fill(P4)
    await submit()
    expect(route.query.overlay).toBe('start')
    w.unmount()
  })

  it('creates a project in the open organisation, and opens it', async () => {
    const w = await mountIt('./CreateDialog.vue', { kind: 'project' })
    useShell().dialog.value = 'new-project'
    await tick()
    expect(document.body.textContent).toContain(`In ${ORG}`)
    await fill(`  ${P4} `)
    await submit()
    expect(api.createProject).toHaveBeenCalledWith('o1', { name: P4 })
    expect(loadMe).toHaveBeenCalled()
    expect(openProject).toHaveBeenCalledWith({ id: 'new', name: P4, orgId: 'o1', role: 'admin' })
    expect(useShell().dialog.value).toBeNull()
    w.unmount()
  })

  async function newProject() {
    const w = await mountIt('./CreateDialog.vue', { kind: 'project' })
    useShell().dialog.value = 'new-project'
    await tick()
    await fill(P4)
    return w
  }
  const start = async (label: string) => {
    ;($$('.gt-modal [role="radio"], .gt-modal input[type="radio"]').find((r) => (r.closest('label') ?? r).textContent!.includes(label)) as HTMLElement).click()
    await tick()
  }

  it('sends the site, the languages and the project to copy from (US-R043 AC-1, AC-8)', async () => {
    const w = await newProject()
    expect(document.body.textContent).toContain('You can add it later')
    await type('Site URL', ' kobber.example ')
    await type('Languages', 'da, en,da')
    expect(document.body.textContent).not.toContain('Project to copy from')
    await start('Components from another project')
    await submit()
    expect(document.body.textContent).toContain('Choose a project.')
    expect(api.createProject).not.toHaveBeenCalled()
    // Nor with a language that is none: it would be left out without a word.
    await type('Languages', 'dansk!,')
    await submit()
    expect(document.body.textContent).toContain('Use language codes such as da')
    expect(api.createProject).not.toHaveBeenCalled()
    await type('Languages', '')
    // Only projects the person can open, by organisation.
    const offered = [...field('Project to copy from').querySelectorAll('option')].map((o) => o.textContent!.trim())
    expect(offered).toEqual(['Choose a project', bandSite.name, P3])
    await type('Project to copy from', 'p3')
    await submit()
    expect(api.createProject).toHaveBeenCalledWith('o1', { name: P4, siteUrl: 'kobber.example', locales: ['da', 'en'], componentsFrom: 'p3' })
    w.unmount()
  })

  it.each([
    ['invalid_site_url', 400, 'Enter the address of a site'],
    ['invalid_locales', 400, 'Use language codes such as da'],
    ['organisation_deleted', 409, 'The organisation has just been deleted.'],
  ])('says what is wrong with a new project: %s', async (code, statusCode, say) => {
    api.createProject.mockRejectedValue({ statusCode, data: { code } })
    const w = await newProject()
    await submit()
    expect(document.body.textContent).toContain(say)
    expect(useShell().dialog.value).toBe('new-project')
    w.unmount()
  })

  it('says when the project to copy from is gone', async () => {
    api.createProject.mockRejectedValue({ statusCode: 409, data: { code: 'source_not_found' } })
    const w = await newProject()
    await start('Components from another project')
    await type('Project to copy from', 'p3')
    await submit()
    expect(document.body.textContent).toContain('That project is gone, or you can no longer open it.')
    w.unmount()
  })

  it('creates an organisation and shows it', async () => {
    const w = await mountIt('./CreateDialog.vue', { kind: 'organisation' })
    useShell().dialog.value = 'new-organisation'
    await tick()
    expect(document.body.textContent).toContain('An organisation holds projects and the people who work on them')
    await fill(ORG3)
    expect(field('Address in Studio').value).toBe('kulturskolen-nephew')
    expect(field('Invite members').placeholder).toBe('Emails, separated by commas')
    expect(document.body.textContent).toContain('You can do this later')
    await submit()
    expect(api.createOrganisation).toHaveBeenCalledWith(ORG3, 'kulturskolen-nephew')
    expect(api.createInvitation).not.toHaveBeenCalled()
    expect(switchOrg).toHaveBeenCalledWith('o9')
    expect(useShell().dialog.value).toBeNull()
    w.unmount()
  })

  it.each([
    ['project', { needsSecondStep: true }, undefined, true],
    ['project', {}, 'missing', false],
    ['organisation', {}, 'missing', true],
    ['organisation', {}, 'unavailable', true],
    ['organisation', { needsSecondStep: true }, 'used', false],
    ['organisation', {}, undefined, false],
  ])('asks for the second sign-in step before a form that would be refused (US-R015): %s %j %s', async (kind, more, secondStep, asks) => {
    org.value = { ...org.value, ...more }
    me.value = { secondStep }
    const w = await mountIt('./CreateDialog.vue', { kind })
    useShell().dialog.value = kind === 'project' ? 'new-project' : 'new-organisation'
    await tick()
    expect(document.body.textContent!.includes('asks for a second step')).toBe(asks)
    expect($('form') === null).toBe(asks)
    expect($('button[type=submit]') === null).toBe(asks)
    w.unmount()
  })

  async function newOrganisation() {
    const w = await mountIt('./CreateDialog.vue', { kind: 'organisation' })
    useShell().dialog.value = 'new-organisation'
    await tick()
    await fill(ORG3)
    return w
  }

  it.each([
    [409, 'address_taken', 'This address is taken. Choose another.'],
    [400, undefined, 'Use 2 to 40 lowercase letters'],
  ])('says under the address what is wrong with it (US-R021): %s', async (statusCode, code, say) => {
    api.createOrganisation.mockRejectedValue({ statusCode, data: { code } })
    const w = await newOrganisation()
    await type('Address in Studio', 'api')
    await submit()
    expect(field('Address in Studio').getAttribute('aria-invalid')).toBe('true')
    expect(document.body.textContent).toContain(say)
    expect(useShell().dialog.value).toBe('new-organisation')
    await type('Address in Studio', 'other')
    expect(document.body.textContent).not.toContain(say)
    w.unmount()
  })

  it('invites the addresses as members with no projects', async () => {
    const w = await newOrganisation()
    await type('Invite members', `${person(0).email}, ${person(1).email}`)
    await submit()
    expect(api.createInvitation.mock.calls).toEqual(
      [0, 1].map((i) => ['o9', { email: person(i).email, orgRole: 'member', grants: [], expiresInDays: 14 }]),
    )
    expect(useShell().dialog.value).toBeNull()
    w.unmount()
  })

  it('creates nothing while something typed is not an address', async () => {
    const w = await newOrganisation()
    await type('Invite members', `${person(0).email}, nobody`)
    await submit()
    expect(document.body.textContent).toContain('Not an email address: nobody')
    expect(api.createOrganisation).not.toHaveBeenCalled()
    w.unmount()
  })

  it('shows the links no mail carried, and whom it could not invite, before it closes', async () => {
    const link = 'https://cms.example.com/invite#token'
    api.createInvitation.mockResolvedValueOnce({ id: 'i1', email: person(0).email, mailed: false, link }).mockRejectedValueOnce({ statusCode: 500 })
    const w = await newOrganisation()
    await type('Invite members', `${person(0).email}, ${person(1).email}`)
    await submit()
    expect($('.gt-copy-box__value')!.textContent).toBe(link)
    expect(document.body.textContent).toContain(`Not invited: ${person(1).email}.`)
    expect(switchOrg).toHaveBeenCalledWith('o9')
    await press('Done')
    expect(useShell().dialog.value).toBeNull()
    w.unmount()
  })

  it.each([
    ['Cancel', () => press('Cancel')],
    ['the close box', () => press('Close')],
    ['Esc', async () => {
      $('.gt-modal input')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
      await tick()
    }],
    ['a click outside', async () => {
      const outside = $('.gt-modal')!
      for (const e of ['mousedown', 'mouseup', 'click']) outside.dispatchEvent(new MouseEvent(e, { bubbles: true }))
      await tick()
    }],
  ])('closes with %s and creates nothing (US-R021)', async (_, close) => {
    const w = await newOrganisation()
    await close()
    expect(useShell().dialog.value).toBeNull()
    expect(api.createOrganisation).not.toHaveBeenCalled()
    w.unmount()
  })

  it('stays open while it saves, so the links it gets are shown', async () => {
    const link = 'https://cms.example.com/invite#token'
    let sent!: (i: unknown) => void
    api.createInvitation.mockReturnValueOnce(new Promise((r) => (sent = r)))
    const w = await newOrganisation()
    await type('Invite members', person(0).email)
    await submit()
    await press('Close')
    await press('Cancel')
    $('.gt-modal')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await tick()
    expect(useShell().dialog.value).toBe('new-organisation')
    sent({ id: 'i1', email: person(0).email, mailed: false, link })
    await tick()
    await tick()
    expect($('.gt-copy-box__value')!.textContent).toBe(link)
    await press('Done')
    expect(useShell().dialog.value).toBeNull()
    w.unmount()
  })

  it.each([
    [403, undefined, 'You may not create this here. Ask an organisation admin.'],
    [409, 'address_taken', 'That name is taken. Try another.'],
    [409, 'too_many_projects', 'The organisation has as many projects as it can have. The administrator of this installation can raise the limit.'],
    [409, 'single_project', 'This installation runs one project.'],
    [409, undefined, 'Could not create it. Try again.'],
    [500, undefined, 'Could not create it. Try again.'],
  ])('says why when the server answers %s with the code %s, and stays open (US-R043, US-R038)', async (status, code, say) => {
    api.createProject.mockRejectedValue({ statusCode: status, data: { code } })
    answer('GET /api/v1/organisations/o1/contacts', { contacts: [{ displayName: person(0).name, role: 'owner' }] })
    const w = await mountIt('./CreateDialog.vue', { kind: 'project' })
    useShell().dialog.value = 'new-project'
    await tick()
    await fill('X')
    await submit()
    expect(document.body.textContent).toContain(say)
    // Whom to ask is for a role that is too low (US-R028).
    expect(document.body.textContent!.includes(`Owners and admins: ${person(0).name}`)).toBe(status === 403)
    expect(useShell().dialog.value).toBe('new-project')
    w.unmount()
  })

  it('says that only the administrator creates organisations when the server refuses one (US-R022)', async () => {
    api.createOrganisation.mockRejectedValue({ statusCode: 403 })
    const w = await mountIt('./CreateDialog.vue', { kind: 'organisation' })
    useShell().dialog.value = 'new-organisation'
    await tick()
    await fill(ORG3)
    await submit()
    expect(document.body.textContent).toContain('Only the administrator of this installation can create organisations.')
    w.unmount()
  })

  it('sends nothing without a name', async () => {
    const w = await mountIt('./CreateDialog.vue', { kind: 'project' })
    useShell().dialog.value = 'new-project'
    await tick()
    await fill('   ')
    await submit()
    expect(api.createProject).not.toHaveBeenCalled()
    w.unmount()
  })
})

describe('Leave project (US-R049)', () => {
  const LEAVE = 'DELETE /api/v1/projects/p1/members/me'
  async function ask() {
    const w = await mountIt('./LeaveProjectDialog.vue')
    useShell().dialog.value = 'leave-project'
    await tick()
    return w
  }

  it('asks first, and then leaves', async () => {
    answer(LEAVE, null)
    const w = await ask()
    expect(dialogText()).toContain(`Leave ${P1}?`)
    expect(dialogText()).toContain('You can no longer open the project.')
    expect(writes()).toEqual([])
    await press('Leave')
    expect(writes().map(([k]) => k)).toEqual([LEAVE])
    expect(endAccess).toHaveBeenCalledOnce()
    expect(useShell().dialog.value).toBeNull()
    w.unmount()
  })

  it('closes when it was refused, and stays in the project', async () => {
    refuse(LEAVE, 409)
    const w = await ask()
    await press('Leave')
    expect(useShell().dialog.value).toBeNull()
    w.unmount()
  })
})
