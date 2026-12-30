import { describe, expect, it } from 'vitest'
import { deliveryResult, emptyForm, eventLabel, formFrom, hostOf, needsHeaderAgain, toInput, type WebhookDelivery, type WebhookTarget } from './webhooks'

const stored: WebhookTarget = {
  id: 'a',
  name: 'Rebuild',
  url: 'https://hooks.example.org/build',
  enabled: false,
  events: ['published'],
  contentTypes: ['post'],
  bodyMode: 'empty',
  hasSecret: true,
  secretHint: '…wxyz',
  headerName: 'Authorization',
  headerHint: '…9876',
  lastCall: null,
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}

describe('toInput', () => {
  it('leaves a blank header value out, so the stored one is kept, and sends a typed one', () => {
    const f = formFrom(stored)
    expect('headerValue' in toInput(f)).toBe(false)
    expect(toInput(f)).toMatchObject({ name: 'Rebuild', enabled: false, bodyMode: 'empty', headerName: 'Authorization' })
    expect('secret' in toInput(f)).toBe(false)
    f.headerValue = 'Bearer new'
    expect(toInput(f)).toMatchObject({ headerValue: 'Bearer new' })
  })

  it('sends no header value without a header name', () => {
    const f = formFrom(stored)
    f.headerName = '  '
    f.headerValue = 'left over'
    const body = toInput(f)
    expect(body.headerName).toBe('')
    expect('headerValue' in body).toBe(false)
  })

  it('trims the name and the url', () => {
    const f = emptyForm()
    f.name = '  Site  '
    f.url = ' https://hooks.example.org/x '
    expect(toInput(f)).toMatchObject({ name: 'Site', url: 'https://hooks.example.org/x' })
  })
})

describe('formFrom', () => {
  it('never carries a secret, and does not share the stored lists', () => {
    const f = formFrom(stored)
    expect(f.headerValue).toBe('')
    f.events.push('deleted')
    expect(stored.events).toEqual(['published'])
  })

  it('starts as a build hook that is on, for what is published and unpublished (US-R330)', () => {
    expect(emptyForm()).toMatchObject({ id: '', enabled: true, bodyMode: 'empty', events: ['published', 'unpublished'] })
  })
})

it('wants the header value again for another host or name, and only then', () => {
  const ask = (more: object, of: WebhookTarget | undefined = stored) => needsHeaderAgain({ ...formFrom(stored), ...more }, of)
  expect(ask({})).toBe(false)
  expect(ask({ url: 'https://hooks.example.org/other' })).toBe(false)
  expect(ask({ url: 'https://hooks.example.org:8443/build' })).toBe(true)
  expect(ask({ url: 'https://other.example.org/build' })).toBe(true)
  expect(ask({ headerName: 'X-Token' })).toBe(true)
  expect(ask({ url: 'https://other.example.org/build', headerValue: 'typed' })).toBe(false)
  expect(ask({ url: 'https://other.example.org/build', headerName: '' })).toBe(false)
  expect(ask({ url: 'https://other.example.org/build' }, { ...stored, headerName: '' })).toBe(false)
})

it('names an event, also one it does not know', () => {
  expect(eventLabel((k) => k, 'draft_saved')).toBe('Draft saved')
  expect(eventLabel((k) => k, 'later')).toBe('later')
  expect(hostOf('not an address')).toBe('')
})

describe('deliveryResult', () => {
  const base = { lastError: '' } as WebhookDelivery
  it('shows the status code, once', () => {
    expect(deliveryResult({ ...base, lastStatus: 204 })).toBe('204')
    expect(deliveryResult({ ...base, lastStatus: 503, lastError: 'http 503' })).toBe('503')
  })
  it('shows the error when no response arrived, and nothing before the first attempt', () => {
    expect(deliveryResult({ ...base, lastError: 'timeout' })).toBe('timeout')
    expect(deliveryResult(base)).toBe('')
  })
})
