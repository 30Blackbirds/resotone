import { createApp, createRouter, toWebHandler } from 'h3'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import draft from './draft.ts'
import headers from './headers.ts'
import page from './page.ts'

vi.mock('#resotone/types', () => ({ default: ['page', 'post'] }))

const app = createApp()
app.use(headers)
app.use(createRouter().get('/_resotone/page/:type/**', page).get('/_resotone/draft/:type/**', draft).get('/**', () => 'the site'))
const site = toWebHandler(app)
const get = (path: string) => site(new Request(`http://site${path}`))

const resotone = vi.fn<typeof fetch>()
const log = vi.spyOn(console, 'error').mockImplementation(() => {})
const answers = (status: number, body: object) => resotone.mockResolvedValue(Response.json(body, { status }))

beforeEach(() => {
  vi.stubGlobal('fetch', resotone)
  vi.stubEnv('RESOTONE_URL', 'http://cms.internal')
  vi.stubEnv('RESOTONE_TOKEN', 'published-key')
  vi.stubEnv('RESOTONE_PREVIEW_TOKEN', 'preview-key')
  vi.stubEnv('RESOTONE_STUDIO', 'https://studio.example.com')
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
  vi.clearAllMocks()
})

const asked = () => resotone.mock.calls.map(([url, init]) => [url, new Headers(init?.headers).get('Authorization')])

it('reads a page with the published key, in the language asked for', async () => {
  answers(200, { slug: 'live' })
  const answer = await get('/_resotone/page/post/releases/bl%C3%A5?locale=da&token=t')
  expect([answer.status, await answer.json()]).toEqual([200, { page: { slug: 'live' } }])
  expect(asked()).toEqual([['http://cms.internal/delivery/v1/post/releases/blå?locale=da', 'Bearer published-key']])
})

it('asks Resotone for no type but those the site shows', async () => {
  for (const type of ['answers', 'singleton', 'by-id', 'preview', 'Page', '%61nswers']) expect([type, (await get(`/_resotone/page/${type}/x`)).status]).toEqual([type, 404])
  expect(resotone).not.toHaveBeenCalled()
})

it('reads a draft with the preview key and a token, and hands over where the bridge is', async () => {
  answers(200, { slug: 'live' })
  const answer = await get('/_resotone/draft/answers/live?token=t&locale=da')
  expect(await answer.json()).toEqual({ page: { slug: 'live' }, bridge: { src: 'http://cms.internal/bridge/v2/resotone-bridge.js', studioOrigin: 'https://studio.example.com' } })
  expect(answer.headers.get('cache-control')).toBe('no-store')
  expect(asked()).toEqual([['http://cms.internal/delivery/v1/preview/answers/live?locale=da&token=t', 'Bearer preview-key']])
})

it('gives no draft without a token, or with one that does not fit', async () => {
  expect((await get('/_resotone/draft/page/live')).status).toBe(404)
  expect(resotone).not.toHaveBeenCalled()
  answers(401, { code: 'invalid_preview_token' })
  const answer = await get('/_resotone/draft/page/live?token=secret-token')
  expect([answer.status, answer.headers.get('cache-control'), await answer.json()]).toEqual([404, 'no-store', { message: 'Page not found' }])
})

it('says why it has no answer in the log, and only there', async () => {
  resotone.mockRejectedValue(new TypeError('connect ECONNREFUSED cms.internal'))
  const answer = await get('/_resotone/draft/page/live?token=secret-token')
  expect([answer.status, await answer.json()]).toEqual([503, { message: 'The content is not available' }])
  expect(log.mock.calls).toEqual([['[@resotone/nuxt] Resotone could not be reached']])
})

it('gives a preview address its headers, also when it is an error', async () => {
  for (const path of ['/preview/page/live?token=t', '/%70review/page/live', '/__nuxt_error?url=/preview/page/live?token=t']) {
    const answer = await get(path)
    const sent = ['content-security-policy', 'cache-control', 'referrer-policy'].map((name) => answer.headers.get(name))
    expect(sent).toEqual(['frame-ancestors https://studio.example.com', 'no-store', 'no-referrer'])
  }
  expect((await get('/live?url=/preview/page/live')).headers.get('cache-control')).toBeNull()
})

it('keeps a preview out of caches when Studio is not set', async () => {
  vi.stubEnv('RESOTONE_STUDIO', '')
  expect((await get('/preview/page/live')).headers.get('cache-control')).toBe('no-store')
  answers(200, { slug: 'live' })
  expect((await get('/_resotone/draft/page/live?token=t')).status).toBe(503)
})
