// A page of components for the tests of the editor (US-R112 to US-R118): a hero
// with buttons, a grid that takes one to three cards, a text, and a component
// the project no longer has. Names and texts are rockfaker's.
import { vi } from 'vitest'
import { ref, type Ref } from 'vue'
import type { DraftApi } from '~/composables/useDraftEditor'
import type { Field } from '~/composables/useResonans'
import type { Body, Model } from '~/utils/editor/componentTree'
import type { EditorDocument } from '~/utils/editor/types'
import { t } from '~/test/nuxt'
import { album, band, richText, text, tour } from '../../test/fake'

const f = (name: string, over: Partial<Field> = {}): Field => ({ name, type: 'string', ...over })

export const model: Model = {
  fields: [
    f('lead', { help: 'Shown in search results' }),
    f('body', { type: 'blocks', allow: ['hero', 'grid', 'prose'] }),
    f('footer', { type: 'component', component: 'card' }),
  ],
  components: [
    { name: 'hero', fields: [f('headline', { useAsTitle: true, required: true }), f('buttons', { type: 'blocks', allow: ['button'], maxItems: 1 })] },
    { name: 'button', fields: [f('text', { useAsTitle: true })] },
    { name: 'grid', fields: [f('items', { type: 'blocks', allow: ['card'], minItems: 1, maxItems: 3 }), f('extras', { type: 'blocks', allow: ['gone'] })] },
    { name: 'card', fields: [f('title', { useAsTitle: true, i18n: true }), f('link'), f('link_text', { showWhen: 'link' }), f('seo', { group: 'SEO' })] },
    { name: 'prose', fields: [f('text', { type: 'richtext' })] },
  ],
}

export const TITLE = album(0).title
const card = (key: string, name: string) => ({ _type: 'card', _key: key, title: { da: name } })
export const pageBody = (): Body => ({
  lead: text(0),
  body: [
    { _type: 'hero', _key: 'hero', headline: band(0).name, buttons: [{ _type: 'button', _key: 'buy', text: tour(0).name }] },
    { _type: 'grid', _key: 'grid', items: [card('card1', band(1).name), card('card2', band(2).name)] },
    { _type: 'prose', _key: 'prose', text: richText(text(1)) },
    { _type: 'gone', _key: 'gone' },
  ],
})

export const pageDocument = (body: Body = pageBody()): EditorDocument => ({
  id: 'd1', type: 'page', title: TITLE, slug: 'home', body, status: 'published', version: 1, createdAt: 't', updatedAt: 't', tags: [],
})

/** An open page and the component editor on it, as the page and Global
 *  settings make them. */
export async function openPage({ body = pageBody(), canEdit = ref(true), content = model }: { body?: Body; canEdit?: Ref<boolean>; content?: Model } = {}) {
  const { useDraftEditor } = await import('~/composables/useDraftEditor')
  const { useComponentEditor } = await import('~/composables/useComponentEditor')
  let stored = pageDocument(body)
  const api = {
    draft: vi.fn(async () => structuredClone(stored)),
    saveDraft: vi.fn(async (_id: string, input: { body?: Body; title?: string }) => (stored = { ...stored, ...structuredClone(input), version: stored.version + 1 })),
  } as unknown as DraftApi
  const ed = useDraftEditor(t, api, () => 'd1')
  await ed.load()
  return { ed, api, editor: useComponentEditor(ed, { model: () => content, canEdit: () => canEdit.value, locale: () => 'da' }) }
}
