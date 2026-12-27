// The rich text box shows what changes outside it, also with the cursor in it
// (US-R122), and leaves the caret alone while its own typing comes back.
import { mount } from '@vue/test-utils'
import { expect, it } from 'vitest'
import { plugins, stubNuxt } from '~/test/nuxt'
import { text } from '../../test/fake'

stubNuxt()
const RichTextField = (await import('./RichTextField.vue')).default
const [first, typed] = [`<p>${text(0)}</p>`, `<p>${text(1)}</p>`]

it('follows an undo while the cursor is in it', async () => {
  const w = mount(RichTextField, { props: { modelValue: first }, global: { plugins: [plugins] }, attachTo: document.body })
  const box = w.get<HTMLElement>('[contenteditable]')
  box.element.focus()
  box.element.innerHTML = typed
  const node = box.element.firstChild
  await box.trigger('input')
  expect(w.emitted('update:modelValue')).toEqual([[typed]])
  await w.setProps({ modelValue: typed })
  expect(box.element.firstChild).toBe(node) // what was typed is not written again
  await w.setProps({ modelValue: first })
  expect(box.element.innerHTML).toBe(first)
  await w.setProps({ modelValue: typed }) // and a redo
  expect(box.element.innerHTML).toBe(typed)
  w.unmount()
})
