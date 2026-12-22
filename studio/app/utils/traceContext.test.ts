import { describe, expect, it } from 'vitest'
import { currentTraceId, isSameOrigin, newTraceparent, traceHeaders } from './traceContext'

const TRACEPARENT = /^00-[0-9a-f]{32}-[0-9a-f]{16}-01$/
const ORIGIN = 'https://cms.example.com'

describe('newTraceparent', () => {
  it('is a valid, sampled W3C traceparent with fresh ids', () => {
    const a = newTraceparent()
    const b = newTraceparent()
    expect(a.header).toMatch(TRACEPARENT)
    expect(a.header).toBe(`00-${a.traceId}-${a.spanId}-01`)
    expect(a.traceId).not.toMatch(/^0+$/)
    expect(a.traceId).not.toBe(b.traceId)
  })
})

describe('isSameOrigin', () => {
  it.each([
    ['/proxy/api/v1/documents', true],
    ['/api/v1/installation/theme', true],
    [`${ORIGIN}/api/v1/schema`, true],
    ['https://api.example.com/api/v1/schema', false],
    ['https://cms.example.com:8443/api/v1/schema', false],
    ['//third-party.example/x', false],
  ])('%s → %s', (url, same) => expect(isSameOrigin(url, ORIGIN)).toBe(same))

  it('is false with no origin to compare with', () => expect(isSameOrigin('/api/v1/x', '')).toBe(false))
})

describe('traceHeaders', () => {
  it('gives a same-origin API call a traceparent and remembers its trace', () => {
    const h = traceHeaders('/proxy/api/v1/documents', ORIGIN)
    expect(h.traceparent).toMatch(TRACEPARENT)
    expect(currentTraceId()).toBe(h.traceparent?.split('-')[1])
  })

  it('gives another origin nothing, and keeps the last trace', () => {
    const before = traceHeaders('/api/v1/schema', ORIGIN).traceparent?.split('-')[1]
    expect(traceHeaders('https://third-party.example/collect', ORIGIN)).toEqual({})
    expect(currentTraceId()).toBe(before)
  })
})
