// The pure parts of examples/nuxt-grundtone: addresses, rich text and the data for search engines.
import { PortableText } from '@portabletext/vue'
import { createSSRApp, h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { describe, expect, it } from 'vitest'
import { questionsData } from '../../../examples/nuxt-grundtone/app/utils/questionsData.ts'
import { richTextParts } from '../../../examples/nuxt-grundtone/app/utils/richText.ts'
import { addressOf, hrefOf, readAddress } from '../../../examples/nuxt-grundtone/shared/utils/languages.ts'
import { text } from '../../../studio/test/fake.ts'

describe('the address of a page', () => {
  it.each([
    ['/', 'en', 'home'],
    ['/about', 'en', 'about'],
    ['/da', 'da', 'home'],
    ['/da/', 'da', 'home'],
    ['/da/news/first', 'da', 'news/first'],
    // English has no prefix, so this is a page with that name.
    ['/en', 'en', 'en'],
    ['/dansk', 'en', 'dansk'],
    // A word every object in JavaScript has.
    ['/constructor/about', 'en', 'constructor/about'],
  ] as const)('%s is in %s the page %s', (path, language, slug) => {
    expect(readAddress(path)).toEqual({ language, slug })
  })

  it('is the same page in each language', () => {
    expect([addressOf('home', 'en'), addressOf('home', 'da'), addressOf('about', 'en'), addressOf('about', 'da')]).toEqual(['/', '/da/', '/about', '/da/about'])
  })
})

describe('a link an editor typed', () => {
  it.each([
    ['/about', '/da/about'],
    ['/', '/da/'],
    ['https://example.com/a', 'https://example.com/a'],
    ['mailto:a@example.com', 'mailto:a@example.com'],
    ['tel:+4512345678', 'tel:+4512345678'],
    ['#questions', '#questions'],
    ['javascript:alert(1)', undefined],
    ['//example.com', undefined],
    ['about', undefined],
  ])('%s leads to %s', (typed, href) => {
    expect(hrefOf(typed, 'da')).toBe(href)
  })
})

describe('rich text', () => {
  const render = (value: object[]) => renderToString(createSSRApp({ render: () => h(PortableText, { value: value as never, components: richTextParts('da'), onMissingComponent: false }) }))
  const block = (words: string, more: object = {}, marks: string[] = []) => ({ _type: 'block', style: 'normal', markDefs: [], children: [{ _type: 'span', text: words, marks }], ...more })

  it('links to a page in the language of the reader, and to other sites as typed', async () => {
    const link = (more: object) => render([block(text(0), { markDefs: [{ _type: 'link', _key: 'l', ...more }] }, ['l'])])
    expect(await link({ page: { type: 'page', slug: 'about' } })).toContain(`<a href="/da/about">${text(0)}</a>`)
    expect(await link({ href: 'https://example.com', newTab: true })).toContain('<a href="https://example.com" target="_blank" rel="noopener">')
  })

  it('has no address for a link that is a script', async () => {
    const html = await render([block(text(0), { markDefs: [{ _type: 'link', _key: 'l', href: 'javascript:alert(1)' }] }, ['l'])])
    expect(html).toContain(text(0))
    expect(html).not.toMatch(/href|javascript/)
  })

  it('draws lists, and a heading of the first level as one of the second', async () => {
    const html = await render([block(text(0), { style: 'h1' }), block(text(1), { listItem: 'bullet', level: 1 }), block(text(2), { listItem: 'number', level: 1 })])
    expect(html).toContain(`<h2>${text(0)}</h2>`)
    expect(html).toMatch(/<ul>.*<\/ul>.*<ol>.*<\/ol>/s)
  })

  it('leaves out what it does not know', async () => {
    const html = await render([{ _type: 'map', _key: 'm', place: text(1) }, block(text(0))])
    expect(html).toContain(text(0))
    expect(html).not.toMatch(new RegExp(`map|${text(1)}`))
  })
})

describe('the questions for search engines', () => {
  const questions = [{ question: text(0), answer: text(1) }]

  it('are those of every block on the page', () => {
    const data = JSON.parse(questionsData([{ _type: 'hero' }, { _type: 'faq', questions }, { _type: 'faq', questions }])!)
    expect(data).toMatchObject({ '@context': 'https://schema.org', '@type': 'FAQPage' })
    expect(data.mainEntity).toHaveLength(2)
    expect(data.mainEntity[0]).toEqual({ '@type': 'Question', name: text(0), acceptedAnswer: { '@type': 'Answer', text: text(1) } })
  })

  it('are not there when the page has none', () => {
    expect(questionsData([{ _type: 'hero' }, { _type: 'faq' }])).toBeUndefined()
  })

  it('cannot end the script they are in', () => {
    const data = questionsData([{ _type: 'faq', questions: [{ question: '</script><b>', answer: text(0) }] }])!
    expect(data).not.toContain('<')
    expect(JSON.parse(data).mainEntity[0].name).toBe('</script><b>')
  })
})
