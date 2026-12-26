// The page tree's way to a new document (US-R111), for those who may make one.
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { TreeItem } from '~/utils/editor/types'
import { album } from '../../../test/fake'
import { navigateTo, plugins, resetNuxt, stubNuxt } from '~/test/nuxt'

stubNuxt()
const tree = vi.fn(async (_f: object): Promise<TreeItem[]> => [])
vi.stubGlobal('useResonans', () => ({ editor: { tree } }))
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

it('US-R209 AC-1: flags a document that breaks its component\'s rules', async () => {
  const item = (i: number, problems?: number): TreeItem => ({ id: `d${i}`, type: 'page', title: album(i).title, slug: `d${i}`, status: 'published', updatedAt: '', problems })
  tree.mockResolvedValueOnce([item(0), item(1, 2)])
  const w = await make(true)
  expect(tree).toHaveBeenCalledWith(expect.objectContaining({ problems: true }))
  const flagged = w.findAll('.pt__flag')
  expect(flagged).toHaveLength(1)
  expect(flagged[0]!.text()).toBe('Needs fixing before it can be published')
  expect(flagged[0]!.element.parentElement!.textContent).toContain(album(1).title)
})
