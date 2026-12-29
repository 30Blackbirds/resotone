// Which broken rules a field shows, and in what words (US-R113 AC-4).
import { describe, expect, it } from 'vitest'
import type { Field } from '~/composables/useResonans'
import { t } from '~/test/nuxt'
import { rulesBroken, type FieldProblem } from './fieldProblems'

const f = (over: Partial<Field> = {}): Field => ({ name: 'headline', type: 'string', ...over })
const p = (path: string, over: Partial<FieldProblem> = {}): FieldProblem => ({ path, field: 'headline', rule: 'maxLength', message: 'headline is longer than 5 characters', ...over })
const shown = (problems: FieldProblem[], field = f(), locale = 'da') => rulesBroken(t, problems, field, 'body.0.headline', 'Headline', locale)

describe('the rules a field breaks', () => {
  it('are its own, with its label for its technical name', () => {
    expect(shown([p('body.0.headline'), p('body.1.headline'), p('lead')])).toEqual([expect.stringMatching(/^Headline .*5/)])
  })
  it('are those of the language on screen', () => {
    const problems = [p('body.0.headline.da')]
    expect(shown(problems, f({ i18n: true }))).toHaveLength(1)
    expect(shown(problems, f({ i18n: true }), 'en')).toEqual([])
  })
  it('are not those of the components in it, which show their own', () => {
    const inside = [p('body.0.headline.2.title')]
    expect(shown(inside, f({ type: 'blocks' }))).toEqual([])
    expect(shown(inside, f({ type: 'link' }))).toHaveLength(1)
  })
  it('leave a target that is gone to the link or reference itself, and to nothing else', () => {
    const gone = [p('body.0.headline', { rule: 'linkTarget', message: 'headline links to a page that no longer exists' })]
    expect(shown(gone, f({ type: 'link' }))).toEqual([])
    expect(shown([p('body.0.headline.1', { rule: 'reference', message: 'headline points to a document that no longer exists' })], f({ type: 'reference' }))).toEqual([])
    expect(shown(gone, f({ type: 'richtext' }))).toHaveLength(1)
    expect(shown([p('body.0.headline', { rule: 'linkTarget', message: 'headline must be an email address' })], f({ type: 'link' }))).toHaveLength(1)
  })
  it('say what to do about a value that is no longer a choice (US-R231)', () => {
    expect(shown([p('body.0.headline', { rule: 'choice', message: 'headline has "tape", which is not one of the choices' })])).toEqual(['Pick another choice. The page cannot be published until then.'])
  })
  it('leave alt text to the file, and say a thing once', () => {
    expect(shown([p('body.0.headline', { rule: 'alt' })])).toEqual([])
    expect(shown([p('body.0.headline'), p('body.0.headline')])).toHaveLength(1)
  })
})
