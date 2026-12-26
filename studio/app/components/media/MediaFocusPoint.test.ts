// The focus point of an image (US-R283): set by a click, moved with the arrow
// keys, taken away with Delete.
import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it } from 'vitest'
import { plugins, resetNuxt, stubNuxt } from '~/test/nuxt'
import { image } from '../../../test/media'

stubNuxt()
const MediaFocusPoint = (await import('./MediaFocusPoint.vue')).default

const { url: src, alt } = image(0)
const make = (props: Record<string, unknown> = {}) =>
  mount(MediaFocusPoint, { props: { src, alt, modelValue: { x: 0.5, y: 0.5 }, ...props }, global: { plugins: [plugins] }, attachTo: document.body })
const last = (w: ReturnType<typeof make>) => w.emitted('update:modelValue')?.at(-1)?.[0] as { x: number; y: number } | null | undefined

beforeEach(resetNuxt)

describe('the focus point', () => {
  it('says how to set it', () => {
    const w = make()
    expect(w.text()).toContain('Click the picture to set the focus point.')
    w.unmount()
  })

  it('moves with the arrow keys, and goes with Delete', async () => {
    const w = make()
    const point = w.get('[tabindex="0"]')
    await point.trigger('keydown', { key: 'ArrowRight' })
    expect(last(w)!.x).toBeGreaterThan(0.5)
    expect(last(w)!.y).toBe(0.5)
    await point.trigger('keydown', { key: 'ArrowUp' })
    expect(last(w)!.y).toBeLessThan(0.5)
    await point.trigger('keydown', { key: 'Delete' })
    expect(last(w)).toBeNull()
    w.unmount()
  })

  it('shows the crops round it', () => {
    const w = make({ modelValue: { x: 0.2, y: 0.8 } })
    expect(w.findAll<HTMLImageElement>('.mf__crop').map((c) => c.element.style.objectPosition)).toEqual(['20% 80%', '20% 80%'])
    w.unmount()
  })
})
