// The invitation screen (US-R008): who may accept, and where it leads.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { computed, defineComponent, h, ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { band, organisation, person } from '../../test/fake'

stubNuxt()
const INVITED = person(1)
const OTHER = person(2)
const ORG = organisation(0).name
const GRANT = { projectId: 'p1', projectName: band(0).name, role: 'editor' }
const user = ref<{ sub: string; email: string } | null>(null)
const signOut = vi.fn(async (_next?: string) => true)
const switchProject = vi.fn()
const canSwitch = ref(false)
vi.stubGlobal('definePageMeta', vi.fn())
vi.stubGlobal('useHead', vi.fn())
vi.stubGlobal('useAuth', () => ({ user, refresh: async () => user.value, signOut, canSwitch, switchProject, signIn: vi.fn() }))
vi.stubGlobal('useAccounts', () => ({ config: ref({ accounts: true }), loadConfig: vi.fn() }))
vi.stubGlobal('takeLinkToken', () => 'token')
const acceptInvitation = vi.fn()
vi.stubGlobal('useResonans', () => ({ acceptInvitation }))
const arrive = vi.fn()
vi.stubGlobal('useArrival', () => ({ arrive }))
const invitation = { orgId: 'o1', orgName: ORG, email: INVITED.email, status: 'pending', grants: [GRANT] }
vi.stubGlobal('$fetch', { raw: vi.fn(async () => ({ ok: true, _data: invitation })) })
vi.stubGlobal('computed', computed)
const SignUp = defineComponent({ emits: ['signed-in'], setup: (_, { emit }) => () => h('button', { onClick: () => emit('signed-in') }, 'Finish sign-up') })
const AuthFrame = (await import('~/components/auth/AuthFrame.vue')).default
const Page = (await import('./invite.vue')).default

let w: VueWrapper
async function open(email?: string) {
  user.value = email ? { sub: 'u1', email } : null
  w = mount(Page, { global: { plugins: [plugins], components: { AuthFrame, AuthSignUpForm: SignUp }, stubs: { AuthSignInForm: true } } })
  await flushPromises()
}
const button = (name: string) => w.findAll('button').find((b) => b.text() === name)
beforeEach(() => {
  w?.unmount()
  resetNuxt()
  sessionStorage.clear()
  vi.clearAllMocks()
  signOut.mockResolvedValue(true)
  canSwitch.value = false
})

it('accepts for the invited person and goes to what it gave', async () => {
  const acceptance = { orgId: 'o1', orgRole: 'member', granted: [GRANT], skipped: [] }
  acceptInvitation.mockResolvedValue(acceptance)
  await open(INVITED.email)
  expect(button('Switch account')).toBeUndefined()
  await button('Accept')!.trigger('click')
  await flushPromises()
  expect(acceptInvitation).toHaveBeenCalledWith('token')
  expect(arrive).toHaveBeenCalledWith([acceptance])
  expect(sessionStorage.length).toBe(0)
})

it('goes to the invited project after creating the account', async () => {
  await open()
  await button('Accept and sign in')!.trigger('click')
  await button('Create an account')!.trigger('click')
  await button('Finish sign-up')!.trigger('click')
  await flushPromises()
  expect(arrive).toHaveBeenCalledWith([{ orgId: 'o1', granted: [GRANT] }])
})

describe('signed in as someone else', () => {
  it('offers to switch account, not to accept', async () => {
    await open(OTHER.email)
    expect(w.text()).toContain(`You are signed in as ${OTHER.email}. This invitation is for ${INVITED.email}.`)
    expect(button('Accept')).toBeUndefined()
    await button('Switch account')!.trigger('click')
    await flushPromises()
    expect(signOut).toHaveBeenCalledWith('/invite')
    // The invitation is still at hand when the page opens again.
    expect(sessionStorage.length).toBe(1)
  })

  it('lets the provider ask who to be, where it can', async () => {
    canSwitch.value = true
    await open(OTHER.email)
    await button('Switch account')!.trigger('click')
    expect(switchProject).toHaveBeenCalledWith('/invite')
    expect(signOut).not.toHaveBeenCalled()
    expect(sessionStorage.length).toBe(1)
  })

  it('says when signing out failed', async () => {
    signOut.mockRejectedValue(new Error('down'))
    await open(OTHER.email)
    await button('Switch account')!.trigger('click')
    await flushPromises()
    expect(w.get('.gt-alert[role="alert"], [role="alert"]').text()).toContain('Logout failed. You are still logged in.')
  })
})
