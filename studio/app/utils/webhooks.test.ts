import { describe, expect, it } from 'vitest'
import { emptyForm, formFrom, toInput, type WebhookTarget } from './webhooks'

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
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
}

describe('toInput', () => {
  it('leaves a blank secret and header value out, so the stored ones are kept', () => {
    const body = toInput(formFrom(stored))
    expect('secret' in body).toBe(false)
    expect('headerValue' in body).toBe(false)
    expect(body).toMatchObject({ name: 'Rebuild', enabled: false, bodyMode: 'empty', headerName: 'Authorization' })
  })

  it('sends a typed secret and header value', () => {
    const f = formFrom(stored)
    f.secret = 'a-new-secret-0123456789'
    f.headerValue = 'Bearer new'
    expect(toInput(f)).toMatchObject({ secret: 'a-new-secret-0123456789', headerValue: 'Bearer new' })
  })

  it('removes the secret only when asked, and that wins over a typed one', () => {
    const f = formFrom(stored)
    f.secret = 'typed-but-then-removed'
    f.removeSecret = true
    expect(toInput(f).secret).toBe('')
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
    expect(f.secret).toBe('')
    expect(f.headerValue).toBe('')
    f.events.push('deleted')
    expect(stored.events).toEqual(['published'])
  })

  it('starts a new target enabled, with every event', () => {
    expect(emptyForm()).toMatchObject({ id: '', enabled: true, events: ['published', 'unpublished', 'deleted'] })
  })
})
