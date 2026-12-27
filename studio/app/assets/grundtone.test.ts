// Studio leaves the look of a choice that is ticked and locked (the last
// allowed kind of a field) to grundtone, whose rule for a ticked one must come
// last: before 3.20.0 such a box looked empty. The test DOM draws nothing, so
// this reads the order in the stylesheet.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { expect, it } from 'vitest'

it('fills a choice that is ticked and locked', () => {
  const css = readFileSync(join(__dirname, '../../node_modules/@grundtone/vue/dist/index.css'), 'utf8')
  const [locked, ticked] = ['disabled', 'checked'].map((state) => css.lastIndexOf(`.gt-choice--${state} .gt-choice__indicator{`))
  expect(locked).toBeGreaterThan(-1)
  expect(ticked).toBeGreaterThan(locked!)
})
