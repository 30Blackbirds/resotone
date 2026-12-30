// Typed choices with names (US-R231).
import { expect, it } from 'vitest'
import { fromRows, newRow, optionName, toRows } from './choices'

const field = { options: ['lp', 'cd', 'tape'], optionNames: { lp: { da: 'Vinylplade', en: 'Vinyl LP' }, cd: { da: 'Cd' } } }

it('a choice is called its name, else that of the main language, else its value', () => {
  expect(['lp', 'cd', 'tape'].map((v) => optionName(field, v, 'en', 'da'))).toEqual(['Vinyl LP', 'Cd', 'tape'])
  // A field from before names, and an API client that sends values alone.
  expect(optionName({ options: ['lp'] }, 'lp', 'en', 'da')).toBe('lp')
})

it('rows say which values are saved, and give back what they were made of', () => {
  const rows = toRows(field, ['lp', 'cd'])
  expect(rows.map((r) => [r.value, r.was])).toEqual([['lp', 'lp'], ['cd', 'cd'], ['tape', '']])
  expect(fromRows(rows)).toEqual(field)
  expect(fromRows(toRows({ options: ['lp'] }, []))).toEqual({ options: ['lp'], optionNames: undefined })
})

it('an empty row is no choice; a name without a value is one the save refuses', () => {
  expect(fromRows([newRow('lp', { da: ' ' }), newRow()])).toEqual({ options: ['lp'], optionNames: undefined })
  expect(fromRows([newRow('', { da: 'Vinylplade' })])).toEqual({ options: [''], optionNames: undefined })
})
