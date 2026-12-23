import { describe, expect, it } from 'vitest'
import { check, matcher, parseFeature, parseStories } from './story-coverage.mjs'

const stories = `# Stories

## Epic

### US-R001 - Create an account (UC-1)
As a person, I want an account.
- The form has three fields (E2E).
- A short password is refused (assumed message) (E2E, API).
- Passwords are hashed (Unit).
- An expired one says so (assumed) (E2E, API); an accepted one says it was used.
- Not E2EX or e2e (Unit, E2E2).
- The flow follows US-R037 (US-R037) (Integration).

\`\`\`gherkin
Scenario: not a criterion
- (E2E)
\`\`\`
- After the block: not a criterion (E2E).

### US-R002 - Confirm (UC-2)
- First (E2E).

**Operations**
- An operation, not a criterion (E2E).

## Epic 2
- Under no story (E2E).

### STORY-9 - Other id shape
- Ignored by the default id pattern (E2E).
`

describe('parseStories', () => {
  it('finds the marked criteria by their place among the story bullets', () => {
    expect(parseStories(stories).map((c) => `${c.story}/${c.n}`)).toEqual(['US-R001/1', 'US-R001/2', 'US-R001/4', 'US-R002/1'])
  })

  it('keeps the text and honours another marker and id pattern', () => {
    const [first] = parseStories(stories)
    expect(first?.text).toBe('The form has three fields (E2E).')
    expect(parseStories(stories, { marker: 'Unit' }).map((c) => `${c.story}/${c.n}`)).toEqual(['US-R001/3', 'US-R001/5'])
    expect(parseStories(stories, { idPattern: 'STORY-\\d+' }).map((c) => `${c.story}/${c.n}`)).toEqual(['STORY-9/1'])
  })
})

const feature = `@US-R001
Feature: Create an account

  @AC-1
  Scenario: Three fields
    Given something

  @AC-2 @AC-4 @fail
  Scenario: Refused
    Given something

  @US-R002
  Rule: A rule
    @AC-1
    Scenario: Confirmed
      Given something

  Scenario: Untagged
    Given something
`

describe('parseFeature', () => {
  it('pairs story and criterion tags from the feature, rule and scenario', () => {
    expect(parseFeature(feature, 'a.feature').map((c) => `${c.story}/${c.n} ${c.where}${c.gap ? ' gap' : ''}`)).toEqual([
      'US-R001/1 a.feature:5',
      'US-R001/2 a.feature:9 gap',
      'US-R001/4 a.feature:9 gap',
      'US-R001/1 a.feature:15',
      'US-R002/1 a.feature:15',
    ])
  })

  it('finds nothing in an empty file', () => {
    expect(parseFeature('', 'empty.feature')).toEqual([])
  })
})

describe('matcher', () => {
  const matching = (entry: string, stories: string[]) => stories.filter((story) => matcher(entry)({ story, n: 1 }))

  it('takes a story, or a range of stories with one prefix', () => {
    expect(matching('US-R014', ['US-R014', 'US-R015'])).toEqual(['US-R014'])
    expect(matching('US-R001..US-R011', ['US-R001', 'US-R007', 'US-R011', 'US-R012', 'US-X001', 'nonsense'])).toEqual([
      'US-R001',
      'US-R007',
      'US-R011',
    ])
  })

  it('takes one criterion of a story', () => {
    const matches = matcher('US-R001 @AC-2')
    expect(matches({ story: 'US-R001', n: 2 })).toBe(true)
    expect(matches({ story: 'US-R001', n: 1 })).toBe(false)
    expect(matches({ story: 'US-R002', n: 2 })).toBe(false)
  })

  it('refuses a range across prefixes', () => {
    expect(() => matcher('US-R001..US-X002')).toThrow(/same prefix/)
  })
})

describe('check', () => {
  const criteria = parseStories(stories)
  const ids = (list: { story: string; n: number }[]) => list.map((c) => `${c.story}/${c.n}`)

  it('reports a key-flow criterion without a scenario, with its flow', () => {
    const result = check(criteria, [], { 'Signing up': ['US-R001 @AC-2'], Confirming: ['US-R002'] })
    expect(result.missing.map((c) => `${c.flow}: ${c.story}/${c.n}`)).toEqual(['Signing up: US-R001/2', 'Confirming: US-R002/1'])
  })

  it('asks for nothing outside the key flows', () => {
    const covers = parseFeature(feature, 'a.feature').filter((c) => c.story === 'US-R002')
    const result = check(criteria, covers, { Confirming: ['US-R002'] })
    expect(ids(result.wanted)).toEqual(['US-R002/1'])
    expect(result.missing).toEqual([])
  })

  it('reports a tag that points at no marked criterion, in a key flow or not', () => {
    const covers = [
      ...parseFeature(feature, 'a.feature'),
      { story: 'US-R001', n: 3, where: 'b.feature:2', gap: true },
      { story: 'US-R002', n: 7, where: 'c.feature:1', gap: false },
      { story: 'US-R999', n: 1, where: 'd.feature:1', gap: false },
    ]
    const result = check(criteria, covers, { 'Signing up': ['US-R001'] })
    expect(result.stale.map((c) => c.where)).toEqual(['b.feature:2', 'c.feature:1', 'd.feature:1'])
    expect(ids(result.gaps)).toEqual(['US-R001/2', 'US-R001/4'])
  })

  it('reports an entry that names no marked criterion', () => {
    const result = check(criteria, [], { 'Signing up': ['US-R001', 'US-R001 @AC-3', 'US-R050..US-R060'] })
    expect(result.unmatched).toEqual([
      { flow: 'Signing up', entry: 'US-R001 @AC-3' },
      { flow: 'Signing up', entry: 'US-R050..US-R060' },
    ])
  })
})
