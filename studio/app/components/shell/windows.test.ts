// The shell's windows: ⌘K (US-R103, US-R104), the overlay (US-R101), the
// shortcuts (US-R106), the API reference (US-R161) and the create dialogs
// (US-R102). GTModal teleports to <body>, so these read the document.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { answer, clearRequests, dialogText, field, manageComponents, press, refuse, stubManage, type, writes } from '~/test/manage'
import { navigateTo, plugins, resetNuxt, route, stubNuxt, stubShell } from '~/test/nuxt'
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
vi.mock('~/pages/dashboard.vue', () => ({ __esModule: true, default: defineComponent({ render: () => h('p', { class: 'body' }, 'activity') }) }))
vi.mock('~/components/shell/GlobalSection.vue', () => ({ __esModule: true, default: defineComponent({ render: () => h('p', { class: 'body' }, 'global') }) }))
vi.mock('~/components/shell/SettingsSection.vue', () => ({ __esModule: true, default: defineComponent({ render: () => h('p', { class: 'body' }, 'settings') }) }))

// jsdom lays nothing out, so it has no scrolling.
Element.prototype.scrollIntoView = vi.fn()
stubNuxt()
const woody: WorkspaceProject = { id: 'p1', name: P1, orgId: 'o1', role: 'admin' }
const projectOpen = ref(true)
const project = ref<WorkspaceProject | null>(woody)
const loadMe = vi.fn(async () => {})
const openProject = vi.fn(async () => {})
const switchOrg = vi.fn(async () => {})
const endAccess = vi.fn(async (act: () => Promise<unknown>) => {
  await act()
  return true
})
vi.stubGlobal('useWorkspace', () => ({
  projectOpen,
  project,
  role: ref('admin'),
  canCreateOrg: ref(true),
  canCreateProject: ref(true),
  org: ref({ id: 'o1', name: ORG, projects: [woody] }),
  orgs: ref([
    { id: 'o1', name: ORG, projects: [woody] },
    { id: 'o2', name: ORG2, projects: [{ id: 'p3', name: P3, orgId: 'o2', role: 'editor' }] },
  ]),
  loadMe,
  openProject,
  switchOrg,
  endAccess,
}))
vi.stubGlobal('useAuth', () => ({ enabled: ref(true) }))
const api = {
  schema: vi.fn(async () => ({ docTypes: [{ type: 'page' }, { type: 'post' }] })),
  listDocuments: vi.fn(async (type: string) =>
    type === 'page' ? [{ id: 'd1', type: 'page', slug: 'home', title: DOC, status: 'published' }] : [],
  ),
  createProject: vi.fn(async () => ({ id: 'new', name: P4, orgId: 'o1' })),
  createOrganisation: vi.fn(async () => ({ id: 'o9', name: ORG3 })),
  createInvitation: vi.fn(),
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
  CopyBox: (await import('~/components/CopyBox.vue')).default,
  InvitationsPassOn: (await import('~/components/invitations/PassOn.vue')).default,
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
  project.value = woody
  api.schema.mockClear()
  api.listDocuments.mockClear()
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
    api.schema.mockRejectedValueOnce(new Error('down'))
    const w = await openPalette()
    expect($('.gt-command-palette__status')?.textContent?.trim()).toBe('Search is not available, try again')
    expect(rows()).toContain('Media')
    w.unmount()
  })

  it('lists no pages or sections outside a project', async () => {
    projectOpen.value = false
    const w = await openPalette()
    expect(api.schema).not.toHaveBeenCalled()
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
  it('chooses nothing when the person stays in a window with unsaved changes', async () => {
    const question = await mountIt('./LeaveDialog.vue')
    const w = await mountIt('./ShellOverlay.vue')
    await useShell().openSection('global')
    useShell().overlayDirty.value = true
    const asked = useMediaOverlay().open()
    await tick()
    $$('button').find((b) => b.textContent?.trim() === 'Keep editing')!.click()
    await tick()
    expect(await asked).toBeNull()
    expect(route.query.overlay).toBe('global')
    question.unmount()
    w.unmount()
  })

  it('opens Media for whoever asks, and closing it answers null', async () => {
    const w = await mountIt('./ShellOverlay.vue')
    const asked = useMediaOverlay().open({ kind: 'image' })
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
    expect(document.body.textContent).toContain(`Delivery API for ${P1}`)
    const code = $$('pre, code').map((c) => c.textContent).join('\n')
    expect(code).toContain('p1')
    expect(code).toContain('https://cms.example.com/delivery/v1/page/home?locale=da')
    expect($('a[href="https://cms.example.com/docs/v1/"]')).not.toBeNull()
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

  it('creates a project in the open organisation, and opens it', async () => {
    const w = await mountIt('./CreateDialog.vue', { kind: 'project' })
    useShell().dialog.value = 'new-project'
    await tick()
    expect(document.body.textContent).toContain(`In ${ORG}`)
    await fill(`  ${P4} `)
    await submit()
    expect(api.createProject).toHaveBeenCalledWith('o1', P4)
    expect(loadMe).toHaveBeenCalled()
    expect(openProject).toHaveBeenCalledWith({ id: 'new', name: P4, orgId: 'o1', role: 'admin' })
    expect(useShell().dialog.value).toBeNull()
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
    expect($('code')!.textContent).toBe(link)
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
    expect($('code')!.textContent).toBe(link)
    await press('Done')
    expect(useShell().dialog.value).toBeNull()
    w.unmount()
  })

  it.each([
    [403, 'You may not create this here. Ask an organisation admin.'],
    [409, 'That name is taken. Try another.'],
    [500, 'Could not create it. Try again.'],
  ])('says why when the server answers %s, and stays open', async (status, say) => {
    api.createProject.mockRejectedValue({ statusCode: status })
    const w = await mountIt('./CreateDialog.vue', { kind: 'project' })
    useShell().dialog.value = 'new-project'
    await tick()
    await fill('X')
    await submit()
    expect(document.body.textContent).toContain(say)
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
