#!/usr/bin/env node
// `pnpm e2e:coverage`: fails when an acceptance criterion of a key flow has no
// scenario, or a scenario points at a criterion that is not one. See
// story-coverage.mjs for the format.
//
// Configuration: e2e/story-coverage.json next to this tool's caller, with
//   stories   directory of the story Markdown files (E2E_STORIES_DIR wins)
//   features  glob of .feature files, from the configuration's directory
//   keyFlows  the flows that must have scenarios: a name, and its stories
//             ("US-R010"), ranges ("US-R001..US-R007") and single criteria
//             ("US-R289 @AC-4")
//   idPattern regular expression of a story id (default US-[A-Z]*\d+)
//   marker    the word a criterion lists in parentheses (default E2E)
import { readFileSync } from 'node:fs'
import { glob, readdir } from 'node:fs/promises'
import path from 'node:path'
import process from 'node:process'
import { check, parseFeature, parseStories } from './story-coverage.mjs'

const configPath = path.resolve(process.argv[2] ?? 'e2e/story-coverage.json')
const base = path.dirname(configPath)
const config = JSON.parse(readFileSync(configPath, 'utf8'))
const opts = { idPattern: config.idPattern, marker: config.marker }

const storiesDir = process.env.E2E_STORIES_DIR || (config.stories && path.resolve(base, config.stories))
if (!storiesDir) {
  console.error('story-coverage: set E2E_STORIES_DIR to the directory of the user stories (or "stories" in the configuration)')
  process.exit(2)
}

let storyFiles
try {
  storyFiles = (await readdir(storiesDir)).filter((f) => f.endsWith('.md')).map((f) => path.join(storiesDir, f))
} catch (err) {
  console.error(`story-coverage: cannot read the stories in ${storiesDir}: ${err.message}`)
  process.exit(2)
}
const criteria = storyFiles.flatMap((f) => parseStories(readFileSync(f, 'utf8'), opts))

const covers = []
for await (const f of glob(config.features, { cwd: base })) {
  covers.push(...parseFeature(readFileSync(path.join(base, f), 'utf8'), f, opts))
}

const { wanted, missing, unmatched, stale, gaps } = check(criteria, covers, config.keyFlows)
if (wanted.length === 0) {
  console.error(`story-coverage: no key flow names a marked criterion in ${storiesDir}; is "keyFlows" or the directory wrong?`)
  process.exit(2)
}
for (const c of missing) console.error(`missing  ${c.story} @AC-${c.n} (${c.flow}): ${c.text}`)
for (const e of unmatched) console.error(`unknown  ${e.entry} (${e.flow}) names no marked criterion`)
for (const c of stale) console.error(`stale    ${c.where}: ${c.story} @AC-${c.n} is not a marked criterion`)
for (const c of gaps) console.log(`gap      ${c.where}: ${c.story} @AC-${c.n} is expected to fail`)
console.log(
  `story-coverage: ${wanted.length - missing.length} of ${wanted.length} key-flow criteria covered; ` +
    `${gaps.length} scenarios are known gaps; ${stale.length} stale tags`,
)
process.exit(missing.length || unmatched.length || stale.length ? 1 : 0)
