// What links and references point to is read once for a whole form (US-R235).
import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'
import { stubNuxt } from '~/test/nuxt'
import type { TreeItem } from '~/utils/editor/types'
import { pageId, treePage } from '../../test/pages'

stubNuxt()
const tree = vi.fn(async (_f: { ids: string[] }): Promise<TreeItem[]> => [])
vi.stubGlobal('useResonans', () => ({ editor: { tree } }))
const { useTargets } = await import('./useTargets')

function use() {
  let outer!: ReturnType<typeof useTargets>
  let inner!: ReturnType<typeof useTargets>
  const Inner = defineComponent(() => ((inner = useTargets()), () => null))
  mount(defineComponent(() => ((outer = useTargets()), () => h(Inner))))
  return { outer, inner }
}
beforeEach(() => {
  tree.mockReset().mockResolvedValue([])
})

it('asks once for everything that is asked for together, and shares the answers', async () => {
  tree.mockResolvedValue([treePage(1)])
  const { outer, inner } = use()
  expect([outer.get(pageId(1)), outer.get(pageId(2)), inner.get(pageId(1))]).toEqual([undefined, undefined, undefined])
  await flushPromises()
  expect(tree.mock.calls).toEqual([[{ ids: [pageId(1), pageId(2)], globals: true }]])
  expect(inner.get(pageId(1))).toEqual(treePage(1))
  expect(inner.get(pageId(2))).toBe('gone')
  await flushPromises()
  expect(tree).toHaveBeenCalledOnce()
})

it('asks in parts for more than one call can name', async () => {
  const { outer } = use()
  for (let i = 0; i < 150; i++) outer.get(pageId(i))
  await flushPromises()
  expect(tree.mock.calls.map(([q]) => q.ids.length)).toEqual([100, 50])
})

it('does not say that something is gone when it could not ask', async () => {
  tree.mockRejectedValue(new Error('500'))
  const { outer } = use()
  outer.get(pageId(1))
  await flushPromises()
  expect(outer.get(pageId(1))).toBe('unread')
})

it('knows what was just chosen, and that a text is no document, without asking', async () => {
  const { outer } = use()
  outer.keep(treePage(3))
  expect(outer.get(pageId(3))).toEqual(treePage(3))
  expect(outer.get('midnat-havn')).toBe('gone')
  expect(outer.get('AB'.repeat(4) + pageId(1).slice(8))).toBeUndefined() // an id in capitals is one
  await flushPromises()
  expect(tree).toHaveBeenCalledOnce()
})
