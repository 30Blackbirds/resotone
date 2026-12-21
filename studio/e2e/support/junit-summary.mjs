#!/usr/bin/env node
// Prints a Markdown line with the totals of a JUnit report, for a CI summary:
//   node e2e/support/junit-summary.mjs test-results/junit.xml >> "$GITHUB_STEP_SUMMARY"
import { existsSync, readFileSync } from 'node:fs'
import process from 'node:process'

const file = process.argv[2] ?? 'test-results/junit.xml'
if (!existsSync(file)) {
  console.log(`### E2E\n\nNo report at ${file}: the run stopped before the tests.`)
  process.exit(0)
}
const xml = readFileSync(file, 'utf8')
const total = (name) => Number(new RegExp(`<testsuites[^>]*\\b${name}="(\\d+)"`).exec(xml)?.[1] ?? 0)
console.log(
  `### E2E\n\n${total('tests')} tests, ${total('failures')} failed, ${total('errors')} errors, ${total('skipped')} skipped`,
)
