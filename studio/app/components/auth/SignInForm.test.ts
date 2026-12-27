// What the sign-in form offers after a refusal (US-R003): the message never
// says why, and where the installation can send mail the confirmation link can
// be sent again.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { person } from '../../../test/fake'

stubNuxt()
const { refusalText } = await import('~/composables/useAccounts')

const config = ref<{ email: boolean; supportAddress?: string }>({ email: true, supportAddress: person(2).email })
const answers: Record<string, { ok: boolean; status: number; code?: string }> = {}
const act = vi.fn(async (action: string, _body: Record<string, unknown>) => answers[action]!)
vi.stubGlobal('useAccounts', () => ({ config }))
vi.stubGlobal('useAccountForm', () => {
  const answer = ref<(typeof answers)[string] | null>(null)
  const error = ref('')
  return {
    busy: ref(false),
    error,
    answer,
    formError: error,
    fieldError: () => '',
    submit: async (action: string, body: Record<string, unknown>) => {
      const a = await act(action, body)
      answer.value = a
      error.value = a.ok ? '' : refusalText((k) => k, a)
      return a
    },
  }
})
const SignInForm = (await import('./SignInForm.vue')).default

async function refused(code: string) {
  answers['sign-in'] = { ok: false, status: code === 'throttled' ? 429 : 401, code }
  const w = mount(SignInForm, { props: { email: person(1).email }, global: { plugins: [plugins] } })
  await w.get('form').trigger('submit')
  await flushPromises()
  return w
}
const again = (w: Awaited<ReturnType<typeof refused>>) => w.findAll('button').find((b) => b.text() === 'Send the link again')

beforeEach(() => {
  resetNuxt()
  act.mockClear()
  config.value = { email: true, supportAddress: person(2).email }
  answers['resend-confirmation'] = { ok: true, status: 202 }
})

describe('a refused sign-in', () => {
  it('says one thing and offers the confirmation link again', async () => {
    const w = await refused('credentials')
    expect(w.get('[role="alert"]').text()).toContain('Wrong email or password.')
    await again(w)!.trigger('click')
    await flushPromises()
    expect(act).toHaveBeenLastCalledWith('resend-confirmation', { email: person(1).email })
  })

  it('offers no link where the installation cannot send mail', async () => {
    config.value = { email: false, supportAddress: person(2).email }
    const w = await refused('credentials')
    expect(again(w)).toBeUndefined()
    // US-R381 AC-4: it names who can help, with an address when there is one.
    expect(w.get('[role="alert"]').text()).toContain('Forgot your password? Ask the administrator of this installation for help.')
    expect(w.get('[role="alert"]').text()).toContain(`Write to ${person(2).email}.`)
    config.value = { email: false }
    const bare = (await refused('credentials')).get('[role="alert"]').text()
    expect(bare).toContain('Ask the administrator')
    expect(bare).not.toContain('Write to')
  })

  it('offers no link when it only has to wait', async () => {
    expect(again(await refused('throttled'))).toBeUndefined()
  })
})
