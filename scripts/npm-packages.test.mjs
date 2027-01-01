// What npm-packages.mjs lets through and what it stops, with packed files made here, and a stand-in for npm.
import assert from 'node:assert/strict'
import { execFileSync, spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { afterEach, beforeEach, describe, it } from 'node:test'
import { fileURLToPath } from 'node:url'
import { check, publish, stage } from './npm-packages.mjs'

const SCRIPT = fileURLToPath(new URL('./npm-packages.mjs', import.meta.url))
const VERSION = '1.2.3'
const FILES = ['package.json', 'README.md', 'LICENSE', 'dist/index.js', 'dist/index.d.ts']
const manifestOf = (name, more = {}) => ({
  name: `@resotone/${name}`,
  version: VERSION,
  license: 'X',
  repository: { type: 'git', url: 'git+https://github.com/30Blackbirds/resotone.git', directory: `packages/${name}` },
  publishConfig: { access: 'public' },
  exports: { '.': { types: './dist/index.d.ts', default: './dist/index.js' } },
  ...more,
})

describe('check', () => {
  const checked = (more, files = FILES) => check({ manifest: manifestOf('client', more), files }, 'client', VERSION)

  it('passes a package that is ready', () => assert.deepEqual(checked({}), []))

  for (const [what, more, files, expected] of [
    ['another name', { name: '@resotone/other' }, FILES, /^name is/],
    ['another version', { version: '0.0.0' }, FILES, /^version is/],
    ['the repository in small letters', { repository: { url: 'git+https://github.com/30blackbirds/resotone.git', directory: 'packages/client' } }, FILES, /^repository\.url is/],
    ['the directory of another package', { repository: { ...manifestOf('client').repository, directory: 'packages/nuxt' } }, FILES, /^repository\.directory is/],
    ['no public access', { publishConfig: undefined }, FILES, /^publishConfig\.access is/],
    ['no exports', { exports: undefined }, FILES, /^exports names no file/],
    ['an entry that was not built', {}, FILES.filter((f) => f !== 'dist/index.js'), /^dist\/index\.js is in exports/],
    ['no README', {}, FILES.filter((f) => f !== 'README.md'), /^README\.md is not/],
    ['no licence', { license: undefined }, FILES, /^"license" is not set$/],
    ['no text of the licence', {}, FILES.filter((f) => f !== 'LICENSE'), /^LICENSE is not/],
    ['a private package', { private: true }, FILES, /^"private" is set$/],
    ['a source file', {}, [...FILES, 'src/index.ts'], /^src\/index\.ts does not belong/],
    ['a settings file', {}, [...FILES, '.env'], /^\.env does not belong/],
    ['a test', {}, [...FILES, 'dist/client.test.js'], /^dist\/client\.test\.js does not belong/],
  ]) {
    it(`finds ${what}`, () => {
      const faults = checked(more, files)
      assert.equal(faults.length, 1, faults.join())
      assert.match(faults[0], expected)
    })
  }
})

describe('publish', () => {
  let dir
  const sources = {}
  /** A packed file, as `pack` leaves it. `added` is what the package.json in the checkout does not have. */
  const packed = (name, more, added) => {
    sources[name] = { ...manifestOf(name, more), version: '0.0.0' }
    const from = join(dir, name)
    for (const f of FILES) {
      mkdirSync(dirname(join(from, 'package', f)), { recursive: true })
      writeFileSync(join(from, 'package', f), f === 'package.json' ? JSON.stringify(manifestOf(name, { ...more, ...added })) : '')
    }
    execFileSync('tar', ['-czf', join(dir, `resotone-${name}-${VERSION}.tgz`), '-C', from, ...FILES.map((f) => `package/${f}`)])
  }
  /** Runs publish against an npm that answers with these statuses, and collects what was published. */
  const run = async (statuses, { failing } = {}) => {
    const put = []
    const error = await publish(VERSION, dir, {
      sourceOf: (name) => sources[name],
      get: async (url) => {
        const status = statuses[url.includes('%2fclient/') ? 'client' : 'nuxt']
        if (!status) throw new TypeError('fetch failed')
        assert.ok(url.endsWith(`/${VERSION}`), url)
        return { status }
      },
      put: (file) => {
        const name = file.includes('-client-') ? 'client' : 'nuxt'
        if (name === failing) throw new Error('npm publish failed')
        put.push(name)
      },
    }).then(() => undefined, (e) => e.message)
    return { put, error }
  }

  beforeEach(() => {
    dir = mkdtempSync(join(tmpdir(), 'npm-packages-'))
    packed('client')
    packed('nuxt')
  })
  afterEach(() => rmSync(dir, { recursive: true, force: true }))

  it('publishes both', async () => {
    assert.deepEqual(await run({ client: 404, nuxt: 404 }), { put: ['client', 'nuxt'], error: undefined })
  })

  it('stops when the second fails, and the next run publishes only that', async () => {
    assert.deepEqual(await run({ client: 404, nuxt: 404 }, { failing: 'nuxt' }), { put: ['client'], error: 'npm publish failed' })
    assert.deepEqual(await run({ client: 200, nuxt: 404 }), { put: ['nuxt'], error: undefined })
  })

  it('does nothing when npm has both', async () => {
    assert.deepEqual(await run({ client: 200, nuxt: 200 }), { put: [], error: undefined })
  })

  it('fails when npm is down, and does not take it for a version that is missing', async () => {
    assert.deepEqual(await run({}), { put: [], error: 'npm does not answer: fetch failed' })
    assert.deepEqual(await run({ client: 503 }), { put: [], error: `npm answered 503 when asked for @resotone/client@${VERSION}` })
  })

  it('publishes neither when one of them has no licence', async () => {
    packed('nuxt', { license: undefined, private: true })
    const { put, error } = await run({ client: 404, nuxt: 404 })
    assert.deepEqual(put, [])
    assert.match(error, /@resotone\/nuxt: "private" is set[^]*@resotone\/nuxt: "license" is not set/)
  })

  for (const added of [{ scripts: { postinstall: 'node x.js' } }, { dependencies: { other: '1.0.0' } }, { bin: './dist/index.js' }]) {
    it(`publishes neither when a build tool has added ${Object.keys(added)}`, async () => {
      packed('nuxt', {}, added)
      const { put, error } = await run({ client: 404, nuxt: 404 })
      assert.deepEqual(put, [])
      assert.match(error, /@resotone\/nuxt: package\.json is not the one in packages\/nuxt$/)
    })
  }

  it('ends the process with an error, in one line that Actions can show', () => {
    packed('client', { license: undefined })
    const { status, stderr } = spawnSync(process.execPath, [SCRIPT, 'publish', VERSION, dir], { encoding: 'utf8', env: { ...process.env, GITHUB_ACTIONS: 'true' } })
    assert.equal(status, 1)
    assert.match(stderr, /^::error title=npm packages::Nothing is published.*"license" is not set.*\n$/)
  })
})

describe('stage', () => {
  let dir
  const packed = (version, { changed, added, files = FILES } = {}) => {
    const from = join(dir, version)
    for (const f of files) {
      mkdirSync(dirname(join(from, 'package', f)), { recursive: true })
      const text = f === 'package.json' ? JSON.stringify(manifestOf('client', { version, ...added })) : f === changed ? 'changed' : ''
      writeFileSync(join(from, 'package', f), text)
    }
    const file = join(dir, `resotone-client-${version}.tgz`)
    execFileSync('tar', ['-czf', file, '-C', from, ...files.map((f) => `package/${f}`)])
    return file
  }
  /** Runs stage for VERSION against an npm whose newest version is `latest`, and collects what it got. */
  const run = async (latest, { npm = '11.15.0', published = false, refuses = false } = {}) => {
    // `stage` checks every package, so the other one must be there.
    const from = join(dir, 'nuxt')
    for (const f of FILES) {
      mkdirSync(dirname(join(from, 'package', f)), { recursive: true })
      writeFileSync(join(from, 'package', f), f === 'package.json' ? JSON.stringify(manifestOf('nuxt')) : '')
    }
    execFileSync('tar', ['-czf', join(dir, `resotone-nuxt-${VERSION}.tgz`), '-C', from, ...FILES.map((f) => `package/${f}`)])
    const put = []
    const said = []
    const error = await stage(VERSION, dir, 'client', {
      npm: () => npm,
      sourceOf: (name) => manifestOf(name),
      say: (line) => said.push(line),
      get: async (url) => {
        if (url.endsWith(`/${VERSION}`)) return { status: published ? 200 : 404 }
        if (url.endsWith('/latest')) return latest ? { status: 200, json: async () => ({ version: latest, dist: { tarball: 'the file' } }) } : { status: 404 }
        assert.equal(url, 'the file')
        return { status: 200, arrayBuffer: async () => readFileSync(join(dir, `resotone-client-${latest}.tgz`)) }
      },
      put: (file) => {
        if (refuses) throw new Error('npm stage failed')
        put.push(file)
      },
    }).then(() => undefined, (e) => e.message)
    return { put, said: said.join(), error }
  }

  beforeEach(() => { dir = mkdtempSync(join(tmpdir(), 'npm-packages-')) })
  afterEach(() => rmSync(dir, { recursive: true, force: true }))

  for (const [what, change] of [['a file', { changed: 'dist/index.js' }], ['the README', { changed: 'README.md' }], ['package.json', { added: { keywords: ['cms'] } }]]) {
    it(`gives npm a version when ${what} has changed, and says what to compare`, async () => {
      const file = packed(VERSION)
      packed('1.2.2', change)
      const { put, said, error } = await run('1.2.2')
      assert.equal(error, undefined)
      assert.deepEqual(put, [file])
      assert.ok(said.includes(createHash('sha1').update(readFileSync(file)).digest('hex')), said)
    })
  }

  it('lists the files that are new, changed and removed', async () => {
    packed(VERSION, { files: [...FILES, 'dist/a`b<i>.js'] })
    packed('1.2.2', { changed: 'dist/index.js', files: [...FILES, 'dist/old.js'] })
    const { said } = await run('1.2.2')
    assert.deepEqual(said.match(/^- .*$/gm), ['- new: `dist/a?b?i?.js`', '- changed: `dist/index.js`', '- removed: `dist/old.js`'])
  })

  it('leaves out a version that holds the same as the newest', async () => {
    packed(VERSION)
    packed('1.2.2')
    assert.deepEqual(await run('1.2.2'), { put: [], said: '@resotone/client has not changed since 1.2.2. There is nothing to approve.', error: undefined })
  })

  it('gives npm the first version after the one made by hand, also when nothing has changed', async () => {
    const file = packed(VERSION)
    packed('0.0.1')
    assert.deepEqual((await run('0.0.1')).put, [file])
  })

  it('leaves out a version that npm has', async () => {
    packed(VERSION)
    assert.deepEqual((await run('1.2.2', { published: true })).put, [])
  })

  it('says that a version may wait already when npm refuses it', async () => {
    packed(VERSION)
    packed('1.2.2', { changed: 'dist/index.js' })
    assert.match((await run('1.2.2', { refuses: true })).error, /^npm did not take @resotone\/client@1\.2\.3;.* may wait for approval already/)
  })

  it('stops when npm is too old or has no first version', async () => {
    packed(VERSION)
    assert.match((await run('1.2.2', { npm: '11.14.9' })).error, /needs 11\.15\.0 or later/)
    assert.match((await run(undefined, { npm: '12.0.0' })).error, /Publish the first version by hand/)
  })
})

describe('the command', () => {
  for (const args of [['stage', '1.2.3', 'd'], ['stage', '1.2.3', 'd', 'other'], ['publish', '1.2.3', 'd', 'client'], [], ['publish'], ['publish', 'v1.2.3', 'd'], ['publish', '', 'd'], ['pack', '1.2.3'], ['dry-run', '1.2.3']]) {
    it(`refuses "${args.join(' ')}"`, () => {
      const { status, stderr } = spawnSync(process.execPath, [SCRIPT, ...args], { encoding: 'utf8', env: { ...process.env, GITHUB_ACTIONS: '' } })
      assert.equal(status, 1)
      assert.match(stderr, /^usage:/)
    })
  }
})
