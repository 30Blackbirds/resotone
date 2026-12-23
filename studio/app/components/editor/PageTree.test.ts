// The page tree's way to a new document (US-R111), for those who may make one.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { navigateTo, plugins, resetNuxt, stubNuxt } from '~/test/nuxt'

stubNuxt()
vi.stubGlobal('useResonans', () => ({ editor: { tree: vi.fn(async () => []) } }))
const PageTree = (await import('./PageTree.vue')).default

const make = async (canEdit: boolean) => {
  const w = mount(PageTree, { props: { types: ['page'], canEdit }, global: { plugins: [plugins], stubs: { EditorStatusLamp: true } } })
  await flushPromises()
  return w
}
const newDocument = (w: Awaited<ReturnType<typeof make>>) => w.findAll('button').find((b) => b.text() === 'New document')

beforeEach(resetNuxt)

describe('New document in the page tree', () => {
  it('opens the new-document page', async () => {
    await newDocument(await make(true))!.trigger('click')
    expect(navigateTo).toHaveBeenCalledWith('/content/new')
  })

  it('is not there for a Viewer', async () => {
    expect(newDocument(await make(false))).toBeUndefined()
  })
})
