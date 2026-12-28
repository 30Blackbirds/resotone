// Steps about writing rich text (US-R118): formatting it, linking to a page,
// pasting, and what a site then reads.
import { expect, type Page } from '@playwright/test'
import { band, text } from '../../test/fake'
import { seed } from '../support/seed'
import { Given, Then, When, type World } from '../support/fixtures'
import { CAMPAIGN, makePage, subject, subjects } from './content'
import { project } from './globals'

const HEADING = band(2).name
const [BOLD, ...REST] = text(3).replace(/[.,!?]/g, '').split(' ').slice(0, 4)
const LINE = [BOLD, ...REST].join(' ')
const LAST = REST.at(-1)!
const PASTED = { heading: band(3).name, item: band(4).name, bold: band(5).name }

interface Block {
  _type: string
  style?: string
  listItem?: string
  markDefs?: { _key: string; kind?: string; page?: { slug: string } }[]
  children: { text: string; marks: string[] }[]
}
const others = new WeakMap<World, { id: string; title: string }>()

const box = (page: Page) => page.getByRole('tabpanel', { name: 'Edit', exact: true }).getByRole('textbox', { name: /^(Words|Body)/ })
const toolbar = (page: Page) => page.getByRole('group', { name: 'Formatting' })
const words = (b: Block) => b.children.map((c) => c.text).join('')

Given('another page is published', async ({ world }) => {
  others.set(world, await makePage(world, CAMPAIGN, 1, true))
})

Given('the project has a page with a text that can only be bold and italic', async ({ world }) => {
  const { s, p, inst } = project(world)
  await seed.component(inst, s, p, CAMPAIGN, 'content_type', [{ name: 'body', type: 'richtext', label: 'Body', formatting: ['boldItalic'] }])
  subjects.set(world, await makePage(world, CAMPAIGN, 0, false))
})

When('I write a heading and a line under it', async ({ page }) => {
  await box(page).click()
  await page.keyboard.press('ControlOrMeta+a')
  await page.keyboard.type(HEADING)
  await toolbar(page).getByRole('combobox', { name: 'Heading' }).selectOption('Heading 2')
  await page.keyboard.press('End')
  await page.keyboard.press('Enter')
  await page.keyboard.type(LINE)
  await expect(box(page).getByRole('heading', { name: HEADING, level: 2 })).toBeVisible()
})

/** Selects a word as a person does, with a double click on it. */
async function selectWord(page: Page, word: string, which: 'first' | 'last') {
  const at = await box(page).evaluate(
    (el, { line, word, last }) => {
      const p = [...el.children].find((c) => c.textContent === line)!
      const texts = document.createTreeWalker(p, NodeFilter.SHOW_TEXT)
      const found: { x: number; y: number }[] = []
      for (let n = texts.nextNode(); n; n = texts.nextNode()) {
        const i = last ? n.textContent!.lastIndexOf(word) : n.textContent!.indexOf(word)
        if (i < 0) continue
        const range = document.createRange()
        range.setStart(n, i)
        range.setEnd(n, i + word.length)
        const r = range.getBoundingClientRect()
        found.push({ x: r.x + r.width / 2, y: r.y + r.height / 2 })
      }
      return found.at(last ? -1 : 0)!
    },
    { line: LINE, word, last: which === 'last' },
  )
  await page.mouse.dblclick(at.x, at.y)
}

When('I make the first word bold with the keys', async ({ page }) => {
  await selectWord(page, BOLD!, 'first')
  await page.keyboard.press('ControlOrMeta+b')
  await expect(toolbar(page).getByRole('button', { name: 'Bold' })).toHaveAttribute('aria-pressed', 'true')
})

When('I link the last word to the other page', async ({ page, world }) => {
  await selectWord(page, LAST, 'last')
  await toolbar(page).getByRole('button', { name: 'Link' }).click()
  const dialog = page.getByRole('dialog', { name: 'Link' })
  await dialog.getByRole('combobox', { name: /Links to/ }).selectOption({ label: 'Pages in this project' })
  await dialog.getByRole('combobox', { name: 'Link to', exact: true }).focus()
  await dialog.getByRole('combobox', { name: 'Link to', exact: true }).selectOption({ label: others.get(world)!.title })
  await dialog.getByRole('button', { name: 'Save link' }).click()
  await expect(dialog).toBeHidden()
  await expect(box(page).locator('a')).toHaveText(LAST)
})

Then('the site reads the heading, the bold word and the address of the other page', async ({ world }) => {
  const { inst } = project(world)
  const url = `${inst.api}/delivery/v1/by-id/${CAMPAIGN}/${subject(world).id}`
  const read = async () => {
    const res = await fetch(url, { headers: { authorization: `Bearer ${world.deliveryKey}` } })
    return res.ok ? ((await res.json()) as { components: { _type: string; words: Block[] }[] }).components.find((c) => c._type === 'prose')!.words : []
  }
  await expect.poll(async () => (await read()).map((b) => [b.style, words(b)])).toEqual([['h2', HEADING], ['normal', LINE]])
  const [, line] = await read()
  expect(line!.children.find((c) => c.marks.includes('strong'))!.text).toBe(BOLD)
  const link = line!.markDefs![0]!
  expect(line!.children.find((c) => c.marks.includes(link._key))!.text).toBe(LAST)
  expect(link.kind).toBe('page')
  expect(link.page!.slug).toContain(world.tag.toLowerCase())
})

Then('the toolbar has {string} and {string} and no {string}', async ({ page }, a: string, b: string, no: string) => {
  for (const name of [a, b]) await expect(toolbar(page).getByRole('button', { name, exact: true })).toBeVisible()
  await expect(toolbar(page).getByLabel(no, { exact: true })).toHaveCount(0)
})

When('I paste a heading, a list and a bold word from another page', async ({ page }) => {
  await box(page).click()
  // The clipboard of the test's browser is not to be had without a permission
  // people do not give; the event is the one a paste sends.
  await box(page).evaluate((el, html) => {
    const data = new DataTransfer()
    data.setData('text/html', html)
    // Firefox gives an event made by a script an empty clipboard of its own.
    const paste = new ClipboardEvent('paste', { bubbles: true, cancelable: true })
    Object.defineProperty(paste, 'clipboardData', { value: data })
    el.dispatchEvent(paste)
  }, `<h1 style="color: red">${PASTED.heading}</h1><ul><li>${PASTED.item}</li></ul><p><b>${PASTED.bold}</b><script>document.title = 'ran'</script></p>`)
})

Then('the words are all there, and only the bold word is formatted', async ({ page }) => {
  for (const w of Object.values(PASTED)) await expect(box(page).getByText(w)).toBeVisible()
  await expect(box(page).locator('strong')).toHaveText(PASTED.bold)
  await expect(box(page).locator('h1, h2, ul, li, [data-list], script, [style*="red"]')).toHaveCount(0)
  await expect(page).not.toHaveTitle('ran')
})

Then('the page is saved with nothing in the text but the words and the bold', async ({ world }) => {
  const { s, p, inst } = project(world)
  const saved = async () => ((await seed.draft(inst, s, p, subject(world).id)).body.body ?? []) as Block[]
  const filled = async () => (await saved()).filter((b) => words(b))
  await expect.poll(async () => (await filled()).map((b) => [b.style, b.listItem, words(b)])).toEqual(Object.values(PASTED).map((w) => ['normal', undefined, w]))
  expect((await filled()).flatMap((b) => b.children.flatMap((c) => c.marks))).toEqual(['strong'])
})
