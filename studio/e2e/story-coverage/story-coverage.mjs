// story-coverage: does every acceptance criterion of a key flow have a Gherkin
// scenario, and does every scenario's tag point at a criterion?
//
// Stories are Markdown. A story starts at a heading that holds its id
// ("### US-R007 - Reset a forgotten password"); its criteria are the "- "
// bullets after the heading, up to the first fenced block or bold section
// ("**Operations**"). A criterion is numbered by its place among them, from 1.
// It can have a scenario when a parenthetical lists the marker among its
// comma-separated items: "... and keeps what I typed (E2E, API)." It must have
// one when the configuration's key flows name it.
//
// A scenario covers criterion n of a story when the story's id and @AC-n are
// both among its tags, on the scenario or on its feature. A scenario tagged
// @fail, @fixme or @skip still covers it, and is reported as a known gap: the
// product does not do what the criterion says yet.
//
// Nothing here knows of a repository, a path or a project: the caller gives
// the texts and the configuration. No browser and no network.
import { AstBuilder, GherkinClassicTokenMatcher, Parser } from '@cucumber/gherkin'
import { IdGenerator } from '@cucumber/messages'

/**
 * @typedef {{ story: string, n: number, text: string }} Criterion
 * @typedef {{ story: string, n: number, where: string, gap: boolean }} Cover
 * @typedef {{ idPattern?: string, marker?: string }} ParseOptions
 */

const DEFAULT_ID = 'US-[A-Z]*\\d+'
const GAP_TAGS = new Set(['@fail', '@fixme', '@skip'])

/**
 * The criteria of every story in a Markdown text that carry the marker.
 * @param {string} markdown
 * @param {ParseOptions} [options]
 * @returns {Criterion[]}
 */
export function parseStories(markdown, { idPattern = DEFAULT_ID, marker = 'E2E' } = {}) {
  const heading = new RegExp(`^#{1,6}\\s+(${idPattern})\\b`)
  /** @type {Criterion[]} */
  const out = []
  let story = ''
  let n = 0
  let open = false // still among the story's criteria
  let fenced = false
  for (const line of markdown.split(/\r?\n/)) {
    if (/^\s*(```|~~~)/.test(line)) {
      fenced = !fenced
      open = false
      continue
    }
    if (fenced) continue
    const h = heading.exec(line)
    if (h) {
      story = h[1]
      n = 0
      open = true
      continue
    }
    if (/^#{1,6}\s/.test(line)) {
      story = ''
      open = false
      continue
    }
    if (!story || !open) continue
    if (/^\*\*[^*]+\*\*/.test(line.trim())) {
      open = false
      continue
    }
    const bullet = /^[-*]\s+(.*)$/.exec(line)
    if (!bullet) continue
    n++
    if (marks(bullet[1], marker)) out.push({ story, n, text: bullet[1].trim() })
  }
  return out
}

/** Whether one of a criterion's parentheticals lists the marker. */
function marks(text, marker) {
  return [...text.matchAll(/\(([^()]*)\)/g)].some((m) => m[1].split(',').some((part) => part.trim() === marker))
}

/**
 * What the scenarios of a feature file cover.
 * @param {string} source the .feature text
 * @param {string} uri where it came from, for messages
 * @param {{ idPattern?: string }} [options]
 * @returns {Cover[]}
 */
export function parseFeature(source, uri, { idPattern = DEFAULT_ID } = {}) {
  const parser = new Parser(new AstBuilder(IdGenerator.uuid()), new GherkinClassicTokenMatcher())
  const doc = parser.parse(source)
  const feature = doc.feature
  if (!feature) return []
  const storyTag = new RegExp(`^@(${idPattern})$`)
  const names = (tags) => tags.map((t) => t.name)
  /** @type {Cover[]} */
  const out = []
  const visit = (children, inherited) => {
    for (const child of children) {
      if (child.rule) visit(child.rule.children, [...inherited, ...names(child.rule.tags)])
      const sc = child.scenario
      if (!sc) continue
      const tags = [...inherited, ...names(sc.tags)]
      const stories = tags.map((t) => storyTag.exec(t)?.[1]).filter(Boolean)
      const ns = tags.map((t) => /^@AC-(\d+)$/.exec(t)?.[1]).filter(Boolean).map(Number)
      const gap = tags.some((t) => GAP_TAGS.has(t))
      for (const story of stories) {
        for (const n of ns) out.push({ story, n, where: `${uri}:${sc.location.line}`, gap })
      }
    }
  }
  visit(feature.children, names(feature.tags))
  return out
}

/**
 * Reads one entry of a key flow: a story ("US-R010"), a range of stories
 * whose ends share a prefix ("US-R001..US-R007"), or one criterion, written as
 * a scenario is tagged ("US-R289 @AC-4").
 * @param {string} entry
 * @returns {(c: { story: string, n: number }) => boolean}
 */
export function matcher(entry) {
  const one = /^(\S+) @AC-(\d+)$/.exec(entry)
  if (one) return (c) => c.story === one[1] && c.n === Number(one[2])
  const [from, to] = entry.split('..')
  if (to === undefined) return (c) => c.story === entry
  const split = (id) => /^(.*?)(\d+)$/.exec(id) ?? []
  const [, prefix, first] = split(from)
  const [, toPrefix, last] = split(to)
  if (prefix === undefined || prefix !== toPrefix) throw new Error(`range "${entry}" needs two ids with the same prefix`)
  return (c) => {
    const [, p, number] = split(c.story)
    return p === prefix && Number(number) >= Number(first) && Number(number) <= Number(last)
  }
}

/**
 * Compares the criteria with the scenarios.
 * @param {Criterion[]} criteria every marked criterion found
 * @param {Cover[]} covers every scenario tag pair found
 * @param {Record<string, string[]>} keyFlows the entries of each key flow, by its name
 */
export function check(criteria, covers, keyFlows) {
  const key = (c) => `${c.story}/${c.n}`
  const known = new Set(criteria.map(key))
  const covered = new Set(covers.map(key))
  const entries = Object.entries(keyFlows).flatMap(([flow, list]) => list.map((entry) => ({ flow, entry, matches: matcher(entry) })))
  const wanted = criteria.flatMap((c) => {
    const found = entries.find((e) => e.matches(c))
    return found ? [{ ...c, flow: found.flow }] : []
  })
  return {
    /** The criteria of the key flows. */
    wanted,
    /** Those of them with no scenario. */
    missing: wanted.filter((c) => !covered.has(key(c))),
    /** Entries that name no marked criterion, and so would ask for nothing. */
    unmatched: entries.filter((e) => !criteria.some(e.matches)).map(({ flow, entry }) => ({ flow, entry })),
    /** A scenario tagged with a criterion that is not marked, or not there. */
    stale: covers.filter((c) => !known.has(key(c))),
    /** Scenarios expected to fail: what the product does not do yet. */
    gaps: covers.filter((c) => c.gap && known.has(key(c))),
  }
}
