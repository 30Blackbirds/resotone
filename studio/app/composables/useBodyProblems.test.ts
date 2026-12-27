// The rule a value breaks, under its field while it is typed (US-R113 AC-4),
// from the question to the API to what a screen reader is told.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref, shallowRef } from 'vue'
import type { Field } from '~/composables/useResonans'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import type { Problem } from '~/utils/components'
import { text } from '../../test/fake'

vi.mock('~/utils/telemetry', () => ({ track: vi.fn() }))
stubNuxt()
let answer: () => Promise<Problem[]>
const bodyProblems = vi.fn((_type: string, _body: object) => answer())
vi.stubGlobal('useMediaOverlay', () => ({ open: vi.fn() }))
vi.stubGlobal('useResonans', () => ({ bodyProblems, request: vi.fn(), editor: { tree: async () => [] } }))
vi.stubGlobal('useChoices', (await import('~/composables/useChoices')).useChoices)
const { useBodyProblems } = await import('./useBodyProblems')
const { useContentLanguages } = await import('./useContentLanguages')
const FieldForm = (await import('~/components/editor/FieldForm.vue')).default
await import('~/components/RichTextField.vue') // SchemaField fetches it when it shows a text

const LONG = (path: string, field = 'lead'): Problem => ({ path, field, rule: 'maxLength', message: `${field} is longer than 5 characters` })
const body = shallowRef<Record<string, unknown>>({})
const type = ref('page')
const canEdit = ref(true)
let w: VueWrapper
function open(...fields: Field[]) {
  const Page = defineComponent(() => {
    useBodyProblems({ type: () => type.value, body: () => body.value, canEdit: () => canEdit.value })
    return () => h(FieldForm, { fields, values: body.value, onUpdate: (k: string, v: unknown) => (body.value = { ...body.value, [k]: v }) })
  })
  w = mount(Page, { global: { plugins: [plugins], stubs: { transition: true, AssetPicker: true } } })
}
/** Long enough for the question to be asked and answered. */
async function wait(ms = 300) {
  await vi.advanceTimersByTimeAsync(ms)
  await flushPromises()
}
const said = () => w.findAll('.rz-field__broken p').map((x) => x.text())
const lead = (over: Partial<Field> = {}): Field => ({ name: 'lead', type: 'string', ...over })

beforeEach(() => {
  resetNuxt()
  vi.useFakeTimers()
  bodyProblems.mockClear()
  answer = async () => []
  body.value = {}
  type.value = 'page'
  canEdit.value = true
})
afterEach(() => {
  w.unmount()
  vi.useRealTimers()
})

describe('a broken rule (US-R113 AC-4)', () => {
  it('is said under the field while it is typed, and read out with it, until it is mended', async () => {
    open(lead())
    await wait()
    expect(said()).toEqual([])
    answer = async () => [LONG('lead')]
    await w.get('input').setValue(text(0))
    await wait()
    expect(bodyProblems).toHaveBeenLastCalledWith('page', { lead: text(0) })
    expect(said()).toEqual(['Lead is longer than 5 characters'])
    const input = w.get('input')
    expect(input.attributes('aria-invalid')).toBe('true')
    expect(input.attributes('aria-describedby')).toBe(w.get('.rz-field__broken').attributes('id'))

    answer = async () => []
    await input.setValue('ok')
    await wait()
    expect(said()).toEqual([])
    expect(input.attributes('aria-invalid')).toBeUndefined()
    expect(input.attributes('aria-describedby')).toBeUndefined()
  })

  it.each<[string, Field, string]>([
    ['a long text', lead({ type: 'text' }), 'textarea'],
    ['a rich text', lead({ type: 'richtext' }), '[contenteditable]'],
    ['a number', lead({ type: 'number' }), 'input'],
    ['a web address', lead({ type: 'url' }), 'input'],
    ['a list of words', lead({ type: 'array' }), '[role="group"]'],
    ['a link', lead({ type: 'link' }), '[role="group"]'],
  ])('is tied to %s', async (_what, field, control) => {
    answer = async () => [LONG('lead')]
    open(field)
    await wait()
    expect(w.get(control).attributes('aria-describedby')).toBe(w.get('.rz-field__broken').attributes('id'))
  })

  it('of a translated field shows in its language only (US-R120)', async () => {
    answer = async () => [LONG('lead.da')]
    open(lead({ i18n: true }))
    await wait()
    expect(said()).toEqual([])
    useContentLanguages().language.value = 'da'
    await flushPromises()
    expect(said()).toHaveLength(1)
  })

  it('is asked about once per pause, and an answer that comes late is not shown over a newer one', async () => {
    open(lead())
    await wait()
    bodyProblems.mockClear()
    for (const n of [1, 2, 3]) {
      body.value = { lead: text(n) }
      await wait(100)
    }
    expect(bodyProblems).not.toHaveBeenCalled()
    let late!: (p: Problem[]) => void
    answer = () => new Promise((done) => (late = done))
    await wait(300)
    expect(bodyProblems).toHaveBeenCalledOnce()
    answer = async () => []
    body.value = { lead: 'ok' }
    await wait()
    late([LONG('lead')])
    await flushPromises()
    expect(said()).toEqual([])
  })

  it('says nothing when the API cannot be asked: Publish asks again', async () => {
    answer = async () => Promise.reject(new Error('offline'))
    open(lead())
    await wait()
    expect(said()).toEqual([])
  })

  it.each([
    ['a Viewer, who can change nothing', () => (canEdit.value = false)],
    ['no document', () => (type.value = '')],
  ])('is not asked about for %s', async (_who, be) => {
    be()
    open(lead())
    await wait()
    expect(bodyProblems).not.toHaveBeenCalled()
  })
})
