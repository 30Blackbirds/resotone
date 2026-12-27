// The generic preview, for a project whose site has no bridge yet: it draws the
// components inside a component too, so each can be selected (US-R112 AC-4).
import { expect, it } from 'vitest'
import { model, pageBody } from '~/test/componentPage'
import { band } from '../../test/fake'
import { renderBody } from './fallbackPreview'

const labels = { document: 'document', unknown: 'unknown' }
function draw(body: Record<string, unknown>) {
  const root = document.createElement('div')
  root.innerHTML = renderBody({ data: { title: band(0).name, ...body }, components: body.body as Record<string, unknown>[] }, model.fields, model.components, labels)
  return root
}

it('draws a card for every component, inside the card of the one it is in', () => {
  const page = draw({ ...pageBody(), footer: { title: band(3).name } })
  const paths = [...page.querySelectorAll<HTMLElement>('.gblk')].map((x) => x.dataset.resotonePath)
  expect(paths).toEqual(['data.title', 'data.footer', 'components.0', 'components.0.buttons.0', 'components.1', 'components.1.items.0', 'components.1.items.1', 'components.2', 'components.3'])
  expect(page.querySelector('[data-resotone-path="components.1"] [data-resotone-path="components.1.items.1"]')).not.toBeNull()
})

it('names a component the project no longer has, and shows nothing of it', () => {
  const page = draw({ body: [{ _type: 'gone', _key: 'k', title: band(4).name }] })
  const card = page.querySelector('[data-resotone-path="components.0"]')!
  expect(card.textContent).toBe('Gone')
})
