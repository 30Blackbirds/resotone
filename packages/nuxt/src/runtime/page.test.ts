// @vitest-environment jsdom
// What a real site does not show: packed.test.ts has the rest.
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createApp, defineComponent, h, shallowRef, Suspense, type App } from 'vue'
import { album } from '../../../../studio/test/fake.ts'
import { resotoneAttrs } from './attrs.ts'
import { useResotonePage } from './page.ts'

const nuxt = vi.hoisted(() => ({ route: { path: '', query: {}, hash: '' }, navigateTo: vi.fn(), start: vi.fn(), stop: vi.fn() }))
vi.mock('nuxt/app', () => ({
  useRoute: () => nuxt.route,
  useNuxtApp: () => ({ runWithContext: (run: () => unknown) => run() }),
  useAsyncData: async (_key: string, read: () => Promise<unknown>) => ({ data: shallowRef(await read()) }),
  useResponseHeader: () => ({}),
  navigateTo: nuxt.navigateTo,
  createError: (of: object) => Object.assign(new Error(), of),
}))
vi.mock('../../../client/src/bridge.ts', () => ({ start: nuxt.start }))

const [before, after] = [album(0).title, album(1).title]
const ask = vi.fn()
let app: App | undefined
let failed: unknown

/** Shows the page of an address, as a site does. */
async function show(path: string, query = {}, options = {}, shown = () => {}) {
  nuxt.route = { path, query, hash: '#top' }
  failed = undefined
  const Page = defineComponent({
    async setup() {
      const page = await useResotonePage<{ title: string }>(path, options)
      return () => h('h1', resotoneAttrs({ path: 'data.title' }), page.value.data.title)
    },
  })
  app = createApp({ render: () => h(Suspense, { onResolve: shown }, { default: () => h(Page) }) })
  app.config.errorHandler = (error) => (failed = error)
  document.body.innerHTML = '<div></div>'
  app.mount(document.body.firstElementChild!)
  await vi.waitFor(() => expect(failed ?? (!app || document.querySelector('h1'))).toBeTruthy())
}
const leave = () => {
  app?.unmount()
  app = undefined
}

beforeEach(() => {
  vi.stubGlobal('$fetch', ask)
  nuxt.start.mockReturnValue(nuxt.stop)
})
afterEach(() => {
  leave()
  vi.unstubAllGlobals()
  vi.resetAllMocks()
})

it('asks for the page, and gives it no marks and no bridge', async () => {
  ask.mockResolvedValue({ page: { slug: 'releases/inside', data: { title: before } } })
  await show('/releases/inside', { token: 't' }, { locale: 'da', type: 'post' })
  expect(ask).toHaveBeenCalledWith('/_resotone/page/post/releases/inside', { query: { locale: 'da' } })
  expect(document.querySelector('h1')!.outerHTML).toBe(`<h1>${before}</h1>`)
  expect([nuxt.start, nuxt.navigateTo].map((f) => f.mock.calls.length)).toEqual([0, 0])
})

it('sends the visitor of a page that has moved on, with the query', async () => {
  ask.mockResolvedValue({ page: { slug: 'new', data: { title: before } } })
  await show('/old', { from: 'mail' })
  expect(nuxt.navigateTo).toHaveBeenCalledWith({ path: '/new', query: { from: 'mail' }, hash: '#top' }, { redirectCode: 301, replace: true })
})

it('draws each change in Studio, until the preview is left', async () => {
  const bridge = { src: 'https://cms.example.com/bridge.js', studioOrigin: 'https://studio.example.com' }
  ask.mockResolvedValue({ page: { slug: 'moved', data: { title: before } }, bridge })
  await show('/preview/page/live', { token: ['t', 'u'], locale: 'da' }, { locale: 'en', type: 'post' })
  expect(ask).toHaveBeenCalledWith('/_resotone/draft/page/live', { query: { locale: 'da', token: 't' } })
  expect(nuxt.navigateTo).not.toHaveBeenCalled()
  await vi.waitFor(() => expect(nuxt.start).toHaveBeenCalledWith({ ...bridge, onUpdate: expect.any(Function) }))
  nuxt.start.mock.calls[0]![0].onUpdate({ data: { title: after } })
  await vi.waitFor(() => expect(document.querySelector('h1')!.outerHTML).toBe(`<h1 data-resotone-path="data.title">${after}</h1>`))
  leave()
  expect(nuxt.stop).toHaveBeenCalledOnce()
})

it('does not start the bridge of a preview that is left before it is loaded', async () => {
  ask.mockResolvedValue({ page: { slug: 'live', data: { title: before } }, bridge: { src: 's', studioOrigin: 'o' } })
  await show('/preview/page/live', { token: 't' }, {}, leave)
  await new Promise((done) => setTimeout(done, 20))
  expect(nuxt.start).not.toHaveBeenCalled()
})

it.each([
  ['/live', { status: 404 }, 404, 'Page not found'],
  ['/preview/page/live', { status: 404 }, 404, 'Open the preview from Studio'],
  ['/live', { status: 503 }, 503, 'The content is not available'],
  ['/live', new TypeError('the site itself does not answer'), 503, 'The content is not available'],
])('answers for %s with an error that has no address in it', async (path, error, statusCode, statusMessage) => {
  ask.mockRejectedValue(error)
  await show(path, { token: 'secret-token' })
  expect(failed).toMatchObject({ statusCode, statusMessage })
  expect(JSON.stringify(failed)).not.toContain('secret-token')
})
