#!/usr/bin/env node
// npm-packages.mjs — packs the npm packages in packages/, checks the packed files and hands them to npm.
//
//   node scripts/npm-packages.mjs dry-run                 # anybody, without a login; publishes nothing
//   node scripts/npm-packages.mjs pack 1.2.3 <dir>        # builds, packs and checks
//   node scripts/npm-packages.mjs stage 1.2.3 <dir> client # checks again; npm keeps it until a person approves
//   node scripts/npm-packages.mjs publish 1.2.3 <dir>     # checks again, and publishes both, by hand
//
// semantic-release.yml runs `pack` and `stage` in separate jobs, because `pack` runs the build tools and
// `stage` has access to npm. So `stage` uses only Node.js and npm, and compares each package.json with
// the one in the checkout: a build tool could have added a script that runs where it is installed.
// How to turn publishing on, and what to do when it fails: docs/npm-packages.md.

import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { appendFileSync, cpSync, existsSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'
import { isDeepStrictEqual } from 'node:util'

const ROOT = fileURLToPath(new URL('../packages', import.meta.url))
const NAMES = ['client', 'nuxt']
const REGISTRY = 'https://registry.npmjs.org'
// npm compares this with the repository that publishes, capital letters included.
const REPOSITORY = 'git+https://github.com/30Blackbirds/resotone.git'
// Higher than any real version, as npm refuses one that is there or is lower than the newest.
const DRY_RUN_VERSION = '999.0.0'

/** @param {string} name */
const manifestOf = (name) => JSON.parse(readFileSync(join(ROOT, name, 'package.json'), 'utf8'))

/**
 * The file `packages/<name>` is packed into.
 * @param {string} name @param {string} version @param {string} dir
 */
const fileOf = (name, version, dir) => join(resolve(dir), `resotone-${name}-${version}.tgz`)

/**
 * Builds `packages/<name>` and packs it with this version. The version is set in a copy, so the
 * checkout does not change.
 * @param {string} name @param {string} version @param {string} dir
 * @returns {string} the packed file
 */
export function pack(name, version, dir) {
  const from = join(ROOT, name)
  execFileSync('pnpm', ['build'], { cwd: from, stdio: ['ignore', 'ignore', 'inherit'] })
  const copy = mkdtempSync(join(tmpdir(), 'resotone-pack-'))
  try {
    const manifest = manifestOf(name)
    for (const path of [...manifest.files, 'README.md']) cpSync(join(from, path), join(copy, path), { recursive: true })
    // One licence text for all the packages.
    if (existsSync(join(ROOT, 'LICENSE'))) cpSync(join(ROOT, 'LICENSE'), join(copy, 'LICENSE'))
    writeFileSync(join(copy, 'package.json'), `${JSON.stringify({ ...manifest, version }, null, 2)}\n`)
    mkdirSync(dir, { recursive: true })
    execFileSync('npm', ['pack', '--ignore-scripts', '--silent', '--pack-destination', resolve(dir)], { cwd: copy, stdio: ['ignore', 'ignore', 'inherit'] })
  } finally {
    rmSync(copy, { recursive: true, force: true })
  }
  return fileOf(name, version, dir)
}

/**
 * What a packed file holds.
 * @param {string} file
 */
function read(file) {
  const tar = (/** @type {string[]} */ ...args) => execFileSync('tar', args, { encoding: 'utf8' })
  return {
    manifest: JSON.parse(tar('-xOzf', file, 'package/package.json')),
    files: tar('-tzf', file).trim().split('\n').map((f) => f.replace(/^package\//, '')),
  }
}

/** Every file that `exports` points at. */
const targets = (/** @type {unknown} */ entry) =>
  typeof entry === 'string' ? [entry.replace(/^\.\//, '')] : Object.values(entry ?? {}).flatMap(targets)

/**
 * `faults`: the packed file is wrong. `missing`: a choice the owner has not made yet, which stops
 * publishing but not a dry run.
 */
export function check({ manifest, files }, name, version) {
  const faults = []
  const missing = []
  const same = (what, is, expected) => is === expected || faults.push(`${what} is ${JSON.stringify(is)}, expected ${JSON.stringify(expected)}`)
  same('name', manifest.name, `@resotone/${name}`)
  same('version', manifest.version, version)
  same('repository.url', manifest.repository?.url, REPOSITORY)
  same('repository.directory', manifest.repository?.directory, `packages/${name}`)
  same('publishConfig.access', manifest.publishConfig?.access, 'public')
  const entries = targets(manifest.exports)
  if (!entries.length) faults.push('exports names no file')
  for (const f of entries) if (!files.includes(f)) faults.push(`${f} is in exports and not in the package`)
  if (!files.includes('README.md')) faults.push('README.md is not in the package')
  for (const f of files) {
    if (!/^(dist\/.+\.(js|d\.ts)|README\.md|LICENSE|package\.json)$/.test(f) || f.includes('.test.')) faults.push(`${f} does not belong in the package`)
  }
  if (manifest.private) missing.push(`"private" is set in packages/${name}/package.json`)
  if (!manifest.license) missing.push(`"license" is not set in packages/${name}/package.json`)
  if (!files.includes('LICENSE')) missing.push('packages/LICENSE, the text of the licence, does not exist')
  return { faults, missing }
}

/** Checks the packed files of all the packages, and throws before anything is published. */
function checkAll(version, dir, { dryRun = false, sourceOf = manifestOf } = {}) {
  const wrong = []
  for (const name of NAMES) {
    const packed = read(fileOf(name, version, dir))
    const { faults, missing } = check(packed, name, version)
    if (!isDeepStrictEqual(packed.manifest, { ...sourceOf(name), version })) faults.push(`package.json is not the one in packages/${name}`)
    console.log(`@resotone/${name}@${version}: ${packed.files.length} files`)
    wrong.push(...(dryRun ? faults : [...faults, ...missing]).map((w) => `@resotone/${name}: ${w}`))
    if (dryRun) for (const m of missing) console.log(`  not ready to publish: ${m}`)
  }
  if (wrong.length) throw new Error(`Nothing is published (docs/npm-packages.md):\n${wrong.map((w) => `  ${w}`).join('\n')}`)
}

/** Asks npm. `undefined` is npm's "there is none"; an answer that is neither yes nor no is an error. */
async function ask(url, what, get) {
  const answer = await get(url, { signal: AbortSignal.timeout(30_000) }).catch((cause) => {
    throw new Error(`npm does not answer: ${cause.message}`, { cause })
  })
  if (answer.status === 200) return answer
  if (answer.status === 404) return undefined
  throw new Error(`npm answered ${answer.status} when asked for ${what}`)
}

/** Whether npm has this version. One that waits for approval does not count, and npm does not tell of it. */
const isPublished = async (name, version, get) =>
  Boolean(await ask(`${REGISTRY}/@resotone%2f${name}/${version}`, `@resotone/${name}@${version}`, get))

/** What a packed file holds, without its version. */
function contentOf(file) {
  const { manifest, files } = read(file)
  const hash = (f) => createHash('sha256').update(execFileSync('tar', ['-xOzf', file, `package/${f}`])).digest('hex')
  return { manifest: { ...manifest, version: '' }, files: Object.fromEntries(files.filter((f) => f !== 'package.json').map((f) => [f, hash(f)])) }
}

/** The newest version on npm, if it holds the same as this file. */
async function sameOnNpm(name, file, get) {
  const what = `the newest @resotone/${name}`
  const answer = await ask(`${REGISTRY}/@resotone%2f${name}/latest`, what, get)
  if (!answer) throw new Error(`npm has no @resotone/${name}. Publish the first version by hand.`)
  const { version, dist } = await answer.json()
  // A version made by hand. npm must hear from the workflow within 48 hours after it was chosen.
  if (version.startsWith('0.')) return undefined
  const packed = await ask(dist.tarball, what, get)
  if (!packed) throw new Error(`npm does not have the file of ${what}`)
  const dir = mkdtempSync(join(tmpdir(), 'resotone-latest-'))
  try {
    const latest = join(dir, 'latest.tgz')
    writeFileSync(latest, Buffer.from(await packed.arrayBuffer()))
    return isDeepStrictEqual(contentOf(latest), contentOf(file)) ? version : undefined
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

const npmPublish = (/** @type {string} */ file, /** @type {string[]} */ ...more) =>
  execFileSync('npm', ['publish', file, '--ignore-scripts', `--registry=${REGISTRY}`, ...more], { stdio: 'inherit' })

/** Publishes what npm does not have, so a run that stopped half way can run again. */
export async function publish(version, dir, { get = fetch, put = npmPublish, sourceOf = manifestOf } = {}) {
  checkAll(version, dir, { sourceOf })
  for (const name of NAMES) {
    if (await isPublished(name, version, get)) console.log(`@resotone/${name}@${version} is on npm already: skipped`)
    else put(fileOf(name, version, dir))
  }
}

const npmStage = (/** @type {string} */ file, /** @type {string[]} */ ...more) =>
  execFileSync('npm', ['stage', 'publish', file, `--registry=${REGISTRY}`, ...more], { stdio: 'inherit' })

const npmVersion = () => execFileSync('npm', ['--version'], { encoding: 'utf8' }).trim()

/**
 * Gives one package to npm, which keeps it until a person approves it. Nothing is done when the newest
 * version on npm holds the same, so that each approval is about a change.
 */
export async function stage(version, dir, name, { get = fetch, put = npmStage, npm = npmVersion, sourceOf = manifestOf, say = summary } = {}) {
  checkAll(version, dir, { sourceOf })
  const [major, minor] = npm().split('.').map(Number)
  if (major < 11 || (major === 11 && minor < 15)) throw new Error(`npm ${npm()} cannot do this. It needs 11.15.0 or later.`)
  const id = `@resotone/${name}@${version}`
  if (await isPublished(name, version, get)) return say(`${id} is on npm already.`)
  const file = fileOf(name, version, dir)
  const same = await sameOnNpm(name, file, get)
  if (same) return say(`@resotone/${name} has not changed since ${same}. There is nothing to approve.`)
  try {
    put(file)
  } catch (cause) {
    throw new Error(`npm did not take ${id}; its own words are above. If this job ran before, ${id} may wait for approval already: look there first (docs/npm-packages.md).`, { cause })
  }
  say(`**${id} waits for approval** on npmjs.com, under Staged Packages. Approve it only if the SHASUM there is \`${createHash('sha1').update(readFileSync(file)).digest('hex')}\`.`)
}

/** On the page of the run, and in the log. */
function summary(/** @type {string} */ line) {
  console.log(line)
  if (process.env.GITHUB_STEP_SUMMARY) appendFileSync(process.env.GITHUB_STEP_SUMMARY, `${line}\n`)
}

function dryRun() {
  const dir = mkdtempSync(join(tmpdir(), 'resotone-npm-'))
  try {
    for (const name of NAMES) pack(name, DRY_RUN_VERSION, dir)
    checkAll(DRY_RUN_VERSION, dir, { dryRun: true })
    for (const name of NAMES) npmPublish(fileOf(name, DRY_RUN_VERSION, dir), '--dry-run')
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

async function main([command, version, dir, name, ...rest]) {
  if (command === 'dry-run' && version === undefined) return dryRun()
  const named = command === 'stage' ? NAMES.includes(name) : name === undefined
  if (!['pack', 'stage', 'publish'].includes(command) || !/^\d+\.\d+\.\d+$/.test(version ?? '') || !dir || !named || rest.length) {
    throw new Error(`usage: npm-packages.mjs dry-run | pack <version> <dir> | stage <version> <dir> <${NAMES.join('|')}> | publish <version> <dir>`)
  }
  if (command === 'stage') return stage(version, dir, name)
  if (command === 'publish') return publish(version, dir)
  for (const name of NAMES) pack(name, version, dir)
  checkAll(version, dir)
}

if (process.argv[1] && realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    await main(process.argv.slice(2))
  } catch (e) {
    // Actions shows this line on the page of the run; %0A is how it writes a new line.
    console.error(process.env.GITHUB_ACTIONS ? `::error title=npm packages::${e.message.replaceAll('\n', '%0A')}` : e.message)
    process.exit(1)
  }
}
