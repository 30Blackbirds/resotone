// A page renamed from its menu while something in it is not saved (US-R126).
import { expect, it } from 'vitest'
import { album, band, text } from '../../../test/fake'
import { carryOver } from './carryOver'

const page = (title: string, body: Record<string, unknown> = {}) => ({ title, slug: 'home', body })

it('takes the new title and keeps what is typed elsewhere', () => {
  const mine = { ...page(album(0).title, { lead: text(1) }), slug: 'typed' }
  expect(carryOver(page(album(0).title, { lead: text(0) }), page(album(1).title, { lead: text(0) }), mine)).toEqual({
    title: album(1).title, slug: 'typed', body: { lead: text(1) },
  })
})

it('takes a title that is a field of the content, in its one language', () => {
  const [before, after] = [{ da: album(0).title, en: album(0).title }, { da: album(1).title, en: album(0).title }]
  const mine = { headline: { da: album(0).title, en: band(0).name }, list: [text(0)] }
  expect(carryOver(page('', { headline: before, list: [] }), page('', { headline: after, list: [] }), page('', mine)).body).toEqual({
    headline: { da: album(1).title, en: band(0).name }, list: [text(0)],
  })
  // From one text to a text per language, and a field that went away.
  expect(carryOver(page('', { headline: 'a', gone: 1 }), page('', { headline: after }), page('', { headline: 'b', gone: 1 })).body).toEqual({ headline: after })
})
