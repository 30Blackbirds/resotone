// With reduced motion Studio cuts every animation short. A toast goes away when
// its countdown animation ends, so that one must keep its length: cut short, the
// message and its Undo were gone before anyone could read them. Grundtone sets
// the length on the countdown itself, as important, which no style sheet beats.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { mount } from '@vue/test-utils'
import { GTToastContainer, useToast } from '@grundtone/vue'
import { nextTick } from 'vue'
import { expect, it } from 'vitest'

it('leaves a toast its time when motion is reduced', async () => {
  const style = document.head.appendChild(document.createElement('style'))
  style.textContent = readFileSync(join(__dirname, 'theme.css'), 'utf8')
  const media = [...style.sheet!.cssRules].filter((r): r is CSSMediaRule => 'media' in r && (r as CSSMediaRule).media.mediaText.includes('prefers-reduced-motion'))
  const short = media.flatMap((m) => [...m.cssRules] as CSSStyleRule[]).filter((r) => r.style.getPropertyValue('animation-duration'))

  const w = mount(GTToastContainer, { attachTo: document.body })
  useToast()('Moved to the Bin', { duration: 10_000 })
  await nextTick()
  const countdown = document.querySelector<HTMLElement>('.gt-toast__countdown')!
  expect(short.some((r) => countdown.matches(r.selectorText))).toBe(true)
  expect(countdown.style.getPropertyValue('animation-duration')).toBe('10000ms')
  expect(countdown.style.getPropertyPriority('animation-duration')).toBe('important')
  w.unmount()
  style.remove()
})
