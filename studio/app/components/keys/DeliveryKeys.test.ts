// The read-only keys of the delivery API (US-R336, US-R337): the list, the
// dialog that makes one and shows it once, and the question before a revoke.
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ApiKey } from '~/composables/useResonans'
import { plugins, resetNuxt, stubNuxt, track } from '~/test/nuxt'
import { tour } from '../../../test/fake'

stubNuxt()
const api = { createApiKey: vi.fn(), revokeApiKey: vi.fn() }
vi.stubGlobal('useResonans', () => api)
const DeliveryKeys = (await import('./DeliveryKeys.vue')).default

const NAME = tour(0).name
// Not a key: the right prefix and nothing that could be one.
const SHOWN = 'rk_prv_shown-once'
const delivery = (more: Partial<ApiKey> = {}): ApiKey => ({
  id: 'k1', name: NAME, access: 'published', masked: 'rk_pub_••••3f9a', createdAt: '2026-01-01T00:00:00Z', ...more,
})

let w: VueWrapper
async function open(keys: ApiKey[] = []) {
  w = mount(DeliveryKeys, { props: { keys }, global: { plugins: [plugins] }, attachTo: document.body })
  await flushPromises()
}
const body = () => document.body.textContent ?? ''
const button = (text: string) => [...document.body.querySelectorAll('button')].filter((b) => b.textContent?.trim() === text).at(-1)
async function press(text: string) {
  button(text)!.click()
  await flushPromises()
}
/** Opens the dialog and waits for it to take the focus, one frame later. */
async function newKey() {
  await press('New key')
  await vi.waitFor(() => expect(document.activeElement?.closest('[role="dialog"]')).toBeTruthy())
}
function field<T extends HTMLElement>(label: string) {
  const l = [...document.body.querySelectorAll('label')].find((x) => x.textContent?.trim().startsWith(label))
  return document.getElementById(l!.htmlFor) as T
}
async function set(label: string, value: string) {
  const el = field<HTMLInputElement | HTMLSelectElement>(label)
  el.value = value
  el.dispatchEvent(new Event(el.tagName === 'SELECT' ? 'change' : 'input'))
  await flushPromises()
}
async function setDate(day: string, month: string, year: string) {
  for (const [label, value] of [['Day', day], ['Month', month], ['Year', year]] as const) await set(label, value)
}

beforeEach(() => {
  w?.unmount()
  document.body.innerHTML = ''
  resetNuxt()
  api.createApiKey.mockReset().mockResolvedValue({ ...delivery(), key: SHOWN })
  api.revokeApiKey.mockReset().mockResolvedValue(delivery())
  vi.stubGlobal('navigator', { clipboard: { writeText: vi.fn().mockResolvedValue(undefined) } })
})

describe('the list', () => {
  it('US-R336 AC-1: has the name, the access, the masked key, the last use and the expiry', async () => {
    const used = '2026-03-04T12:00:00Z'
    await open([
      delivery(),
      delivery({ id: 'k2', name: tour(1).name, access: 'preview', masked: 'rk_prv_••••81c2', lastUsedAt: used, expiresAt: '2020-01-01T00:00:00Z' }),
    ])
    const [first, second] = [...document.body.querySelectorAll('tbody tr')].map((r) => r.textContent ?? '')
    for (const text of [NAME, 'Published', 'rk_pub_••••3f9a', 'Never']) expect(first).toContain(text)
    for (const text of [tour(1).name, 'Drafts and published', 'rk_prv_••••81c2', '4 Mar 2026', 'Expired 1 Jan 2020']) {
      expect(second).toContain(text)
    }
  })

  it('says what to do when there is none', async () => {
    await open()
    expect(body()).toContain('No keys yet')
    expect(body()).toContain('Create one so your site can read content')
  })
})

describe('a new key', () => {
  it('US-R336 AC-2, AC-3, AC-9: takes a name and an access, no end date, and is shown once', async () => {
    await open()
    await newKey()
    expect([...field<HTMLSelectElement>('Access').options].filter((o) => !o.disabled).map((o) => o.text)).toEqual(['Published', 'Drafts and published'])
    await set('Name', `  ${NAME} `)
    await set('Access', 'preview')
    await press('Create')
    expect(api.createApiKey).toHaveBeenCalledWith({ name: NAME, access: 'preview', expiresAt: undefined })
    expect(w.emitted('changed')).toHaveLength(1)
    expect(body()).toContain(SHOWN)
    expect(body()).toContain('You cannot see this again')
    expect(document.activeElement).toBe(button('Copy'))
    await press('Copy')
    expect(navigator.clipboard.writeText).toHaveBeenCalledWith(SHOWN)
    await press('Done')
    await press('New key')
    expect(body()).not.toContain(SHOWN)
    expect(field<HTMLInputElement>('Name').value).toBe('')
  })

  it('US-R336 AC-10: is counted by its access, without the key or its name', async () => {
    await open()
    await press('New key')
    await set('Name', NAME)
    await press('Create')
    expect(track.mock.calls).toEqual([['apikey.created', { access: 'published' }]])
  })

  it('says how to copy it by hand when the browser will not', async () => {
    vi.stubGlobal('navigator', {})
    await open()
    await press('New key')
    await set('Name', NAME)
    await press('Create')
    await press('Copy')
    expect(body()).toContain('The text is selected. Copy it from there.')
  })

  it('US-R336 AC-9: works to the end of the day that was chosen', async () => {
    await open()
    await press('New key')
    await set('Name', NAME)
    const year = new Date().getFullYear() + 1
    await setDate('2', '3', String(year))
    await press('Create')
    expect(api.createApiKey).toHaveBeenCalledWith(expect.objectContaining({ expiresAt: new Date(year, 2, 2, 23, 59).toISOString() }))
  })

  it.each([
    ['no name', ' ', null, 'Give the key a name.'],
    ['a day that has passed', NAME, ['1', '1', '2020'], 'Pick a date in the future'],
    ['half a date', NAME, ['1', '', ''], 'Pick a date in the future'],
  ] as const)('is not sent with %s', async (_, name, date, says) => {
    await open()
    await press('New key')
    await set('Name', name)
    if (date) await setDate(date[0], date[1], date[2])
    await press('Create')
    expect(body()).toContain(says)
    expect(api.createApiKey).not.toHaveBeenCalled()
  })

  it.each([
    [{ statusCode: 409, data: { code: 'name_taken' } }, 'A key with this name already exists'],
    [{ statusCode: 409, data: { error: 'too many' } }, 'The project has as many keys as it can hold.'],
    [{ statusCode: 403 }, 'Only developers and administrators can manage keys.'],
    [{ statusCode: 500, data: { error: 'internal error' } }, 'Something went wrong. Try again.'],
  ])('US-R336 AC-6: says why it was refused (%o)', async (refusal, says) => {
    api.createApiKey.mockRejectedValue(refusal)
    await open()
    await press('New key')
    await set('Name', NAME)
    await press('Create')
    expect(body()).toContain(says)
    expect(field<HTMLInputElement>('Name').value).toBe(NAME)
    expect(w.emitted('changed')).toBeUndefined()
  })
})

describe('revoking', () => {
  it('US-R337 AC-1: names the key and says what stops before it does it', async () => {
    await open([delivery()])
    await press('Revoke')
    expect(body()).toContain(`Revoke ${NAME}?`)
    expect(body()).toContain('Sites that use this key stop getting content at once.')
    expect(api.revokeApiKey).not.toHaveBeenCalled()
    await press('Revoke')
    expect(api.revokeApiKey).toHaveBeenCalledWith('k1')
    expect(w.emitted('changed')).toHaveLength(1)
    expect(track.mock.calls).toEqual([['apikey.revoked', { access: 'published' }]])
  })

  it('leaves the key alone when the person cancels', async () => {
    await open([delivery()])
    await press('Revoke')
    await press('Cancel')
    expect(api.revokeApiKey).not.toHaveBeenCalled()
  })

  it('does not say it is revoked when it was refused', async () => {
    api.revokeApiKey.mockRejectedValue({ statusCode: 404 })
    await open([delivery()])
    await press('Revoke')
    await press('Revoke')
    expect(track).not.toHaveBeenCalled()
    expect(w.emitted('changed')).toBeUndefined()
  })
})
