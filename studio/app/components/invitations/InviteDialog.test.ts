// The invite dialog (US-R035): an address, a role in the organisation and a
// role in each project, never above the inviter's own.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { accounts, plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { WorkspaceOrg } from '~/utils/workspace'
import { band, organisation, person } from '../../../test/fake'

stubNuxt()
const api = { createInvitation: vi.fn() }
vi.stubGlobal('useResonans', () => api)
const InviteDialog = (await import('./InviteDialog.vue')).default
const P1 = band(0).name
const P2 = band(1).name
const EMAIL = person(3).email
const org = (role: WorkspaceOrg['role']): WorkspaceOrg => ({
  id: 'o1',
  name: organisation(0).name,
  role,
  canCreateProject: role !== 'member',
  projects: [
    { id: 'p1', name: P1, orgId: 'o1', role: 'admin' },
    { id: 'p2', name: P2, orgId: 'o1', role: 'admin' },
  ],
})

let w: VueWrapper
async function open(role: WorkspaceOrg['role'] = 'owner', projectId?: string) {
  const o = org(role)
  w = mount(InviteDialog, {
    props: { open: true, org: o, project: o.projects.find((p) => p.id === projectId) },
    global: { plugins: [plugins] },
    attachTo: document.body,
  })
  await flushPromises()
}
const field = <T extends HTMLElement>(label: string) => {
  const l = [...document.body.querySelectorAll('label')].find((x) => x.textContent?.trim().startsWith(label))
  return (l ? document.getElementById(l.htmlFor) : null) as T | null
}
const options = (label: string) => [...field<HTMLSelectElement>(label)!.options].filter((o) => !o.disabled).map((o) => o.text)
async function set(label: string, value: string) {
  const el = field<HTMLInputElement | HTMLSelectElement>(label)!
  el.value = value
  el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input'))
  await flushPromises()
}
const send = async () => {
  ;[...document.body.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Send invitation')!.click()
  await flushPromises()
}

beforeEach(() => {
  w?.unmount()
  document.body.innerHTML = ''
  resetNuxt()
  api.createInvitation.mockReset().mockResolvedValue({ id: 'i1', mailed: true })
})

describe('from the organisation', () => {
  it('sends the address, the roles and the lifetime', async () => {
    await open()
    await set('Email', `  ${EMAIL} `)
    await set(P2, 'publisher')
    await set('Valid for', '30')
    await send()
    expect(api.createInvitation).toHaveBeenCalledWith('o1', {
      email: EMAIL,
      orgRole: 'member',
      grants: [{ projectId: 'p2', role: 'publisher' }],
      expiresInDays: 30,
    })
    expect(w.emitted('sent')).toEqual([[{ id: 'i1', mailed: true }]])
    expect(w.emitted('update:open')).toEqual([[false]])
  })

  it.each([
    ['owner', ['Member', 'Admin', 'Owner']],
    ['admin', ['Member', 'Admin']],
  ] as const)('offers an %s no role above their own', async (role, want) => {
    await open(role)
    expect(options('Role in organisation')).toEqual(want)
  })

  it('asks for no project roles for someone who will reach every project', async () => {
    await open()
    await set(P1, 'editor')
    await set('Role in organisation', 'admin')
    expect(field(P1)).toBeNull()
    expect(document.body.textContent).toContain('Owners and admins can open every project.')
    await set('Email', EMAIL)
    await send()
    expect(api.createInvitation).toHaveBeenCalledWith('o1', expect.objectContaining({ orgRole: 'admin', grants: [] }))
  })
})

describe('from a project', () => {
  it('gives a role in that project only, as a member of the organisation', async () => {
    await open('member', 'p1')
    expect(field('Role in organisation')).toBeNull()
    expect(field(P2)).toBeNull()
    const choices = [...document.body.querySelectorAll<HTMLInputElement>('input[type="radio"]')]
    expect(choices.map((c) => [c.value, c.checked])).toEqual([['viewer', false], ['reviewer', false], ['editor', true], ['publisher', false], ['admin', false]])
    await set('Email', EMAIL)
    await send()
    expect(api.createInvitation).toHaveBeenCalledWith('o1', expect.objectContaining({
      orgRole: 'member',
      grants: [{ projectId: 'p1', role: 'editor' }],
    }))
  })

  it('says what each role can do beside it, and gives the one chosen', async () => {
    await open('member', 'p1')
    const reviewer = document.body.querySelector<HTMLInputElement>('input[type="radio"][value="reviewer"]')!
    expect(reviewer.labels![0]!.textContent).toContain('Reads, comments, and approves pages or sends them back')
    reviewer.click()
    await set('Email', EMAIL)
    await send()
    expect(api.createInvitation).toHaveBeenCalledWith('o1', expect.objectContaining({ grants: [{ projectId: 'p1', role: 'reviewer' }] }))
  })
})

it('stays open with what was typed and says why it was refused', async () => {
  api.createInvitation.mockRejectedValue({ status: 409, data: { code: 'already_invited' } })
  await open()
  await set('Email', EMAIL)
  await send()
  expect(document.body.querySelector('[role="alert"]')?.textContent).toContain('This address already has an open invitation.')
  expect(field<HTMLInputElement>('Email')!.value).toBe(EMAIL)
  expect(w.emitted('sent')).toBeUndefined()
})

it('starts empty each time it opens', async () => {
  await open()
  await set('Email', EMAIL)
  await w.setProps({ open: false })
  await w.setProps({ open: true })
  await flushPromises()
  expect(field<HTMLInputElement>('Email')!.value).toBe('')
})

describe('on an installation that cannot send email (US-R381 AC-5)', () => {
  const buttons = () => [...document.body.querySelectorAll('button')].map((b) => b.textContent?.trim())
  it.each([['the organisation', undefined], ['a project', 'p1']])('says so before anything is made, from %s, and offers no sending', async (_, project) => {
    accounts.value = { email: false }
    await open('owner', project)
    expect(document.body.textContent).toContain('This installation cannot send email. You get a link to send to them yourself.')
    expect(buttons()).toContain('Create invitation')
    expect(buttons()).not.toContain('Send invitation')
    expect(api.createInvitation).not.toHaveBeenCalled()
  })

  it.each([[{ email: true }], [null]])('says nothing of it when it can, or when that is not known: %j', async (config) => {
    accounts.value = config
    await open()
    expect(document.body.textContent).not.toContain('cannot send email')
    expect(buttons()).toContain('Send invitation')
  })
})
