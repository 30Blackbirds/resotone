// The generic preview, for a project whose site has no bridge yet: it draws the
// components inside a component too, so each can be selected (US-R112 AC-4).
import { afterEach, expect, it } from 'vitest'
import { model, pageBody } from '~/test/componentPage'
import { band } from '../../test/fake'
import { BRIDGE_VERSION, FROM_STUDIO } from './visualEditing'
import { buildSrcdoc, renderBody } from './fallbackPreview'

const labels = { document: 'document', unknown: 'unknown' }
let frame: HTMLIFrameElement
afterEach(() => frame?.remove())
/** Runs the preview's own script on the page, as its iframe does. */
function draw(body: Record<string, unknown>, components = model.components) {
  const tree = renderBody({ data: { title: band(0).name, ...body }, components: body.body as Record<string, unknown>[] }, model.fields, components, labels)
  frame = document.body.appendChild(document.createElement('iframe'))
  const doc = frame.contentDocument!
  const page = new DOMParser().parseFromString(buildSrcdoc('https://studio.example', {}, 'Selected'), 'text/html')
  doc.body.innerHTML = '<main id="fp"></main>'
  let hear: (e: unknown) => void = () => {}
  const parent = { postMessage: () => {} }
  new Function('document', 'parent', 'addEventListener', page.querySelector('script')!.textContent!)(doc, parent, (_: string, fn: typeof hear) => (hear = fn))
  hear({ source: parent, origin: 'https://studio.example', data: { source: FROM_STUDIO, v: BRIDGE_VERSION, type: 'render', tree } })
  return doc.querySelector('main')!
}

it('draws a card for every component, inside the card of the one it is in', () => {
  const page = draw({ ...pageBody(), footer: { title: band(3).name } })
  const paths = [...page.querySelectorAll<HTMLElement>('.gblk')].map((x) => x.dataset.resotonePath)
  expect(paths).toEqual(['data.title', 'data.footer', 'components.0', 'components.0.buttons.0', 'components.1', 'components.1.items.0', 'components.1.items.1', 'components.2', 'components.3'])
  expect(page.querySelector('[data-resotone-path="components.1"] [data-resotone-path="components.1.items.1"]')).not.toBeNull()
})

it('calls a choice what it is called, also when there are several (US-R231)', () => {
  const field = { name: 'format', type: 'enum' as const, options: ['lp', 'cd'] }
  const body = { data: { format: 'lp' }, components: [{ _type: 'record', _key: 'k', format: ['lp', 'cd'] }] }
  const tree = renderBody(body, [field], [{ name: 'record', fields: [{ ...field, multiple: true }] }], labels, (_, v) => ({ lp: 'Vinyl LP' })[v] ?? '')
  expect(JSON.stringify(tree)).toContain('Vinyl LP')
  expect(JSON.stringify(tree)).toContain('Vinyl LP, cd')
})

it('names a component the project no longer has, and shows nothing of it', () => {
  const page = draw({ body: [{ _type: 'gone', _key: 'k', title: band(4).name }] })
  const card = page.querySelector('[data-resotone-path="components.0"]')!
  expect(card.textContent).toBe('Gone')
})

it('draws rich text as elements, and whatever is in it as text', () => {
  const words = '<img src=x onerror=alert(1)>'
  const link = (key: string, target: string) => ({ _type: 'link', _key: key, kind: 'url', target })
  const value = [
    { _type: 'block', _key: 'a', style: 'h2', children: [{ _type: 'span', text: words, marks: ['strong'] }] },
    { _type: 'block', _key: 'b', markDefs: [link('l', 'https://example.com'), link('m', 'javascript:alert(1)')], children: [{ _type: 'span', text: 'ok', marks: ['l'] }, { _type: 'span', text: 'bad', marks: ['m'] }] },
  ]
  const page = draw({ body: [{ _type: 'note', _key: 'k', value }] }, [...model.components, { name: 'note', fields: [{ name: 'value', type: 'richtext' }] }])
  expect(page.querySelector('h2 strong')!.textContent).toBe(words)
  expect(page.querySelector('img')).toBeNull()
  expect([...page.querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['https://example.com', null])
  expect(page.querySelector('.tag svg')).not.toBeNull()
})
