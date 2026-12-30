// The right side of the editor: five panels behind a rail of icons, each with
// its name for a screen reader and its heading in the panel.
import { mount } from '@vue/test-utils'
import { beforeEach, expect, it } from 'vitest'
import { defineComponent, h } from 'vue'
import { pageDocument, TITLE } from '~/test/componentPage'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'

stubNuxt()
const EditorRail = (await import('./EditorRail.vue')).default
const panel = defineComponent(() => () => h('p'))
const open = (props: Record<string, unknown> = {}) =>
  mount(EditorRail, {
    attachTo: document.body,
    props: {
      doc: pageDocument(), title: TITLE, slug: 'home', componentKey: '', locale: 'en', canEdit: true, canPublish: true, busy: false, slugLocked: false, slugError: '',
      componentName: (key: string) => (key === 'hero' ? 'hero' : undefined), members: [], commentRights: {}, ...props,
    } as never,
    global: { plugins: [plugins], components: { EditorInfoPanel: panel, EditorCommentsPanel: panel, EditorHistoryPanel: panel, EditorJsonPanel: panel } },
  })
const headings = (w: ReturnType<typeof open>) => w.findAll('h2').map((x) => x.text())
beforeEach(resetNuxt)

it('names every panel in the rail, and over the panel that is open', async () => {
  const w = open()
  const tabs = w.findAll('[role="tab"]')
  expect(w.get('[role="tablist"]').attributes()).toMatchObject({ 'aria-label': 'Page details', 'aria-orientation': 'vertical' })
  expect(tabs.map((x) => x.text())).toEqual(['Edit', 'Info', 'Comments', 'History', 'JSON'])
  expect(tabs.every((x) => x.find('svg').exists())).toBe(true)
  for (const x of tabs.slice(0, 4)) {
    await x.trigger('click')
    expect(headings(w)).toEqual([x.text()])
  }
  await tabs[4]!.trigger('click')
  expect(headings(w)).toEqual([]) // JSON has its own, beside Copy and Download
  w.unmount()
})

it('goes from panel to panel with the arrow keys', async () => {
  const w = open()
  await w.get('[role="tab"]').trigger('keydown', { key: 'ArrowDown' })
  expect(headings(w)).toEqual(['Info'])
  expect(document.activeElement!.textContent).toContain('Info')
  w.unmount()
})

it('leaves the heading to the component that is chosen, while it is on the page', () => {
  expect(headings(open({ componentKey: 'hero' }))).toEqual([])
  expect(headings(open({ componentKey: 'gone' }))).toEqual(['Edit'])
})
