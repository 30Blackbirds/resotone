import { createServer, type IncomingMessage, type ServerResponse } from 'node:http'
import type { AddressInfo } from 'node:net'
import { inspect } from 'node:util'
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import fake from '../../../internal/testfake/rockfaker.seed-42.json' with { type: 'json' }
import { createClient, ResotoneError } from './index.ts'

const KEY = 'test-key'
const PREVIEW_KEY = 'test-preview-key'
const TOKEN = 'test-token'
const page = { slug: 'midnat-havn', data: { title: fake.albums[0]!.title } }

let asked: IncomingMessage[]
let answer: (res: ServerResponse, req: IncomingMessage) => void
const json = (status: number, body: unknown) => (res: ServerResponse) => void res.writeHead(status).end(JSON.stringify(body))

const server = createServer((req, res) => {
  asked.push(req)
  answer(res, req)
})
let url: string
beforeAll(async () => {
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done))
  url = `http://127.0.0.1:${(server.address() as AddressInfo).port}`
})
afterAll(() => {
  server.closeAllConnections()
  server.close()
})
beforeEach(() => {
  asked = []
  answer = json(200, page)
})

const client = (more = {}) => createClient({ url, key: KEY, previewKey: PREVIEW_KEY, studio: 'https://studio.example.com', ...more })
const failure = (p: Promise<unknown>): Promise<Error & { status?: number }> => p.then(() => Promise.reject(new Error('it did not fail')), (e) => e)

describe('page', () => {
  it('asks for the page with the key of published content', async () => {
    expect(await client().page('midnat-havn')).toEqual(page)
    expect(asked[0]!.url).toBe('/delivery/v1/page/midnat-havn?')
    expect(asked[0]!.headers.authorization).toBe(`Bearer ${KEY}`)
  })

  it('takes a type, and a language before the one of the client', async () => {
    const danish = client({ locale: 'da' })
    await danish.page('a', { type: 'post', locale: 'en' })
    await danish.page('a', { locale: null })
    expect(asked.map((r) => r.url)).toEqual(['/delivery/v1/post/a?locale=en', '/delivery/v1/page/a?locale=da'])
  })

  it.each([['releases/midnat-havn'], ['/releases/midnat-havn/'], [['releases', 'midnat-havn']]])('takes an address with several parts: %j', async (slug) => {
    await client().page(slug)
    expect(asked[0]!.url).toBe('/delivery/v1/page/releases/midnat-havn?')
  })

  it('takes letters of any language', async () => {
    await client().page('fjord-på-ø')
    expect(decodeURI(asked[0]!.url!)).toBe('/delivery/v1/page/fjord-på-ø?')
  })

  it.each(['', '/', '../../api/v1/me', 'a/../b', 'a?draft=true', 'a#b', 'a b', 'a%2Fb', 'a\\b', 'http://x.test'])('does not ask for an address that no page can have: %j', async (slug) => {
    expect(await client().page(slug)).toBeNull()
    expect(await client().draft({ type: 'page', slug, token: TOKEN })).toBeNull()
    expect(await client().page('a', { type: slug })).toBeNull()
    expect(asked).toHaveLength(0)
  })

  it('follows a page that has moved and gives the slug it has now', async () => {
    answer = (res, req) => (req.url!.includes('/old') ? void res.writeHead(307, { Location: 'midnat-havn' }).end('{}') : json(200, page)(res))
    expect((await client().page('old'))?.slug).toBe('midnat-havn')
  })

  it('keeps the path an installation is under', async () => {
    await client({ url: `${url}/cms/` }).page('a')
    expect(asked[0]!.url).toBe('/cms/delivery/v1/page/a?')
  })
})

describe('draft', () => {
  const draft = { type: 'post', slug: 'midnat-havn', token: TOKEN }

  it('asks with the token and the key that reads drafts', async () => {
    expect(await client().draft({ ...draft, locale: 'da' })).toEqual(page)
    expect(asked[0]!.url).toBe(`/delivery/v1/preview/post/midnat-havn?locale=da&token=${TOKEN}`)
    expect(asked[0]!.headers.authorization).toBe(`Bearer ${PREVIEW_KEY}`)
  })

  it.each([undefined, null, ''])('asks for nothing when the token is %j', async (token) => {
    expect(await client().draft({ ...draft, token })).toBeNull()
    expect(asked).toHaveLength(0)
  })

  it.each([401, 403])('is null when the token is refused with %i', async (status) => {
    answer = json(status, { error: 'x', code: 'invalid_preview_token' })
    expect(await client().draft(draft)).toBeNull()
  })

  it('fails when the key is what is refused', async () => {
    answer = json(403, { error: 'the key does not read this draft' })
    expect(await failure(client().draft(draft))).toMatchObject({ status: 403, message: 'Resotone answered 403 for post/midnat-havn. Check previewKey' })
  })
})

it('single asks for global settings by name', async () => {
  expect(await client().single('Header', { locale: 'en' })).toEqual(page)
  expect(asked[0]!.url).toBe('/delivery/v1/singleton/Header?locale=en')
  expect(asked[0]!.headers.authorization).toBe(`Bearer ${KEY}`)
})

describe('what goes wrong', () => {
  it('is null for 404 only', async () => {
    answer = json(404, { error: 'not found' })
    expect(await client().page('a')).toBeNull()
    expect(await client().single('Header')).toBeNull()
    for (const status of [400, 401, 403, 429, 500, 503]) {
      answer = json(status, { error: 'x' })
      const error = await failure(client().page('a'))
      expect(error).toBeInstanceOf(ResotoneError)
      expect(error.status).toBe(status)
    }
  })

  it('has the status of a refusal that is not JSON', async () => {
    answer = (res) => void res.writeHead(502).end('<h1>Bad gateway</h1>')
    expect(await failure(client().page('a'))).toMatchObject({ name: 'ResotoneError', status: 502 })
  })

  it('says that something else than Resotone answered', async () => {
    answer = (res) => void res.end('<h1>Studio</h1>')
    expect(await failure(client().page('a'))).toMatchObject({ status: 200, message: expect.stringContaining('not JSON') })
  })

  it('stops waiting after the timeout, also for the rest of an answer', async () => {
    for (const slow of [() => {}, (res: ServerResponse) => void res.writeHead(200).write('{')]) {
      answer = slow
      const error = await failure(client({ timeout: 50 }).page('a'))
      expect(error).toBeInstanceOf(ResotoneError)
      expect(error.message).toBe('Resotone did not answer within 50 ms')
      expect(error.status).toBeUndefined()
    }
  })

  it('stops with the reason of the signal', async () => {
    const stop = new AbortController()
    answer = () => stop.abort(new Error('the visitor left'))
    expect((await failure(client().page('a', { signal: stop.signal }))).message).toBe('the visitor left')
    expect((await failure(client().draft({ type: 'page', slug: 'a', token: TOKEN, signal: stop.signal }))).message).toBe('the visitor left')
  })

  it('says that nothing answers', async () => {
    expect(await failure(client({ url: 'http://127.0.0.1:1' }).page('a'))).toMatchObject({ name: 'ResotoneError', status: undefined, message: 'Resotone could not be reached' })
  })

  it('never says a key, a token or a password', async () => {
    const draft = { type: 'page', slug: 'a', token: TOKEN }
    const errors = [
      await failure(client({ url: 'http://127.0.0.1:1' }).draft(draft)),
      await failure(client({ url: `http://user:${KEY}@cms.example.com` }).page('a')),
      await failure(client({ url: KEY }).page('a')),
      await failure(client({ key: `${KEY}\n` }).page('a')),
      await failure(client({ previewKey: `${PREVIEW_KEY} ø` }).draft(draft)),
    ]
    for (const body of ['x', JSON.stringify({ error: `${KEY} ${PREVIEW_KEY} ${TOKEN}` })]) {
      for (const status of [200, 401, 500]) {
        answer = (res) => void res.writeHead(status).end(status === 200 ? `<p>${body}` : body)
        errors.push(await failure(client().page('a')), await failure(client().draft(draft)))
      }
    }
    for (const error of errors) expect(inspect(error, { depth: 9 })).not.toMatch(/test-(preview-)?key|test-token/)
    expect(inspect(client(), { depth: 9, showHidden: true })).not.toMatch(/test-(preview-)?key/)
  })
})

describe('the settings', () => {
  it('are checked when they are used, so a site builds without them', async () => {
    const empty = createClient({ url: undefined, key: undefined })
    await expect(empty.page('a')).rejects.toThrow('key is not set')
    await expect(empty.draft({ type: 'page', slug: 'a', token: TOKEN })).rejects.toThrow('previewKey is not set')
    await expect(createClient({ url: '', key: KEY }).page('a')).rejects.toThrow('url is not set')
    expect(() => empty.previewHeaders()).toThrow('studio is not set')
    expect(() => empty.bridge()).toThrow('url is not set')
  })

  it.each(['cms.example.com', 'ftp://cms.example.com', 'https://cms.example.com/?a=b', 'https://cms.example.com/#a'])('refuse %s as the address of the installation', async (wrong) => {
    await expect(client({ url: wrong }).page('a')).rejects.toThrow('url must be an address')
  })

  it('give a preview page its headers and its bridge', () => {
    const preview = createClient({ url: 'https://cms.example.com/', key: KEY, studio: 'https://studio.example.com/' })
    expect(preview.previewHeaders()).toEqual({
      'Content-Security-Policy': 'frame-ancestors https://studio.example.com',
      'Cache-Control': 'no-store',
      'Referrer-Policy': 'no-referrer',
    })
    expect(preview.bridge()).toEqual({ src: 'https://cms.example.com/bridge/v2/resotone-bridge.js', studioOrigin: 'https://studio.example.com' })
    expect(() => client({ studio: 'https://studio.example.com/edit' }).bridge()).toThrow('without a path')
  })
})

describe('in a browser', () => {
  const inBrowser = async (path: string) => {
    vi.resetModules()
    vi.stubGlobal('document', {})
    try {
      return await import(path)
    } finally {
      vi.unstubAllGlobals()
    }
  }

  it.each(['./index.ts', './server-only.ts'])('%s does not load', async (path) => {
    await expect(inBrowser(path)).rejects.toThrow('runs on its server only')
  })

  it('the bridge loads', async () => {
    expect(Object.keys(await inBrowser('./bridge.ts')).sort()).toEqual(['attrs', 'start'])
  })
})
