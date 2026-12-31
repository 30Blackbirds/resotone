import { describe, expect, it } from 'vitest'
import { person } from '../../test/fake'
import { prepareReport, scrub } from './errorReport'

const maja = person(4)
const TRACE = '4bf92f3577b34da6a3ce929d0e0e4736'

describe('prepareReport', () => {
  it('tags the report with the trace id', () => {
    const out = prepareReport({ tags: { area: 'editor' } }, TRACE)
    expect(out.tags).toEqual({ area: 'editor', trace_id: TRACE })
  })

  it('leaves the tags alone without a trace id', () => {
    expect(prepareReport({ tags: { area: 'editor' } }, undefined).tags).toEqual({ area: 'editor' })
  })

  it('drops cookies, credentials, query strings and email-shaped text', () => {
    const out = prepareReport(
      {
        message: `Could not save for ${maja.email}`,
        request: {
          url: `https://cms.example.com/content?q=${maja.email}#token=abc`,
          query_string: `q=${maja.email}`,
          cookies: { session: 'sealed' },
          data: { name: maja.name },
          headers: { Authorization: 'Bearer t', Cookie: 'session=sealed', 'User-Agent': 'test' },
        },
        breadcrumbs: [{ category: 'fetch', data: { url: '/proxy/api/v1/documents/tree?q=Draft', method: 'GET' } }],
        user: { email: maja.email, id: 'u-1' },
      },
      TRACE,
    )
    const text = JSON.stringify(out)
    for (const leak of [maja.email, maja.name, 'Bearer', 'sealed', 'q=', 'token=']) expect(text).not.toContain(leak)
    expect(out.request?.url).toBe('https://cms.example.com/content')
    expect(out.request?.headers).toEqual({ 'User-Agent': 'test' })
    expect(out.user).toEqual({ id: 'u-1' })
    expect(text).toContain('[email]')
  })
})

describe('scrub', () => {
  // US-R336 AC-10
  it.each(['rsk_', 'rk_pub_', 'rk_prv_', 'rws_'])('masks a key that starts with %s, whole or cut short', (prefix) => {
    const secret = 'ab12'.repeat(8)
    for (const key of [prefix + secret, `${prefix}${secret}_${secret}_${'Zz-_'.repeat(10)}`]) {
      const out = JSON.stringify(scrub({ message: `Could not use ${key}`, breadcrumbs: [{ data: { value: key } }] }))
      expect(out).not.toContain('ab12')
      expect(out).toContain('Could not use [key]')
    }
  })

  it('keeps the masked form of a key, which says nothing', () => {
    expect(scrub('rk_pub_••••3f9a')).toBe('rk_pub_••••3f9a')
  })

  it('keeps what is not personal', () => {
    expect(scrub({ count: 3, ok: true, none: null, list: ['a'] })).toEqual({ count: 3, ok: true, none: null, list: ['a'] })
  })
})
