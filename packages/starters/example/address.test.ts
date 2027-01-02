// Where the setup of examples/nuxt-grundtone sends a password or a token, and where it does not.
import { spawn } from 'node:child_process'
import { chmodSync, cpSync, mkdtempSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { createServer, type IncomingMessage, type RequestListener } from 'node:http'
import type { AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { resotoneAddress } from '../../../examples/nuxt-grundtone/setup/address.mjs'

const SETUP = join(import.meta.dirname, '../../../examples/nuxt-grundtone/setup')

describe('the address of Resotone', () => {
  it.each(['https://cms.example.com', 'http://localhost:3000', 'http://cms.localhost', 'http://127.0.0.1:3000', 'http://127.1.2.3', 'http://[::1]:3000'])('takes %s', (address) => {
    expect(resotoneAddress(address)).toBe(new URL(address).href)
  })

  it.each(['http://cms.example.com', 'http://192.168.1.2:3000', 'http://localhost.example.com', 'http://127.0.0.1.example.com', 'http://localhost@example.com'])('refuses %s, and says how to allow it', (address) => {
    expect(() => resotoneAddress(address)).toThrow('RESOTONE_ALLOW_HTTP=1')
    expect(resotoneAddress(address, { allowHttp: true })).toBe(new URL(address).href)
  })

  it.each(['', 'cms.example.com', 'ftp://example.com'])('says that "%s" is not one', (address) => {
    expect(() => resotoneAddress(address, { allowHttp: true })).toThrow('not a web address')
  })
})

describe('npm run setup', () => {
  let dir: string
  let stops: (() => void)[]
  beforeEach(() => {
    dir = mkdtempSync(join(tmpdir(), 'resotone-setup-'))
    cpSync(SETUP, join(dir, 'setup'), { recursive: true })
    stops = [() => rmSync(dir, { recursive: true, force: true })]
  })
  afterEach(() => stops.forEach((stop) => stop()))

  /** A server that keeps what it was asked. */
  async function listen(answer: RequestListener) {
    const asked: IncomingMessage[] = []
    const server = createServer((request, response) => (asked.push(request), answer(request, response)))
    await new Promise<void>((done) => server.listen(0, '127.0.0.1', done))
    stops.push(() => server.close())
    return { asked, url: `http://127.0.0.1:${(server.address() as AddressInfo).port}` }
  }

  async function setup(env: Record<string, string>) {
    const child = spawn(process.execPath, ['setup/setup.mjs'], { cwd: dir, env: { PATH: process.env.PATH, ...env } })
    let said = ''
    for (const out of [child.stdout, child.stderr]) out.on('data', (words) => (said += words))
    child.stdin.on('error', () => {}) // it can end before it reads
    child.stdin.end('owner@example.com\nnot-a-real-one\n')
    const code = await new Promise((done) => child.on('close', done))
    return { code, said }
  }

  it.each([{}, { RESOTONE_SETUP_TOKEN: 'made-up' }])('sends nothing on to another server, with %o', async (env) => {
    const other = await listen((_, response) => response.end('{}'))
    const first = await listen((request, response) => response.writeHead(307, { location: other.url + request.url }).end())
    const { code, said } = await setup({ RESOTONE_URL: first.url, ...env })
    expect(code).toBe(1)
    expect(said).toContain(`sends on to ${other.url}`)
    expect(first.asked).toHaveLength(1)
    expect(other.asked).toHaveLength(0)
  })

  it('asks for no password when the address is not encrypted', async () => {
    const { code, said } = await setup({ RESOTONE_URL: 'http://cms.example.com' })
    expect(code).toBe(1)
    expect(said).toContain('RESOTONE_ALLOW_HTTP=1')
    expect(said).not.toContain('Password')
  })

  /** As much of Resotone as a setup that has nothing to add asks for. */
  const filled: RequestListener = (request, response) => {
    const path = request.url!.replace('/api/v1/', '')
    const component = (name: string, ...fields: string[]) => ({ id: name, name, fields: fields.map((field) => ({ name: field })) })
    const answers: Record<string, object> = {
      'auth/sign-in': { token: 'made-up' },
      me: { orgs: [{ name: 'Example', projects: [{ id: 'p', name: 'Site' }] }] },
      'settings/languages': { chosen: true, locales: ['en', 'da'] },
      components: { components: [component('page', 'shareImage'), component('faq', 'heading', 'questions'), component('SiteSettings', 'siteName', 'description', 'footerText', 'shareImage')] },
      globals: { globals: ['SiteSettings', 'Header', 'Header-da', 'Footer', 'Footer-da'].map((name) => ({ component: { name }, document: { version: 1 } })) },
      'settings/preview-addresses': { addresses: [{ url: 'http://localhost:3100/preview' }] },
      'api-keys': { key: 'made-up' },
    }
    response.end(JSON.stringify(answers[path] ?? { id: path }))
  }

  it('signs out again, and lets only you read the keys', async () => {
    writeFileSync(join(dir, '.env'), 'RESOTONE_TOKEN=\n')
    chmodSync(join(dir, '.env'), 0o644)
    const server = await listen(filled)
    const { code, said } = await setup({ RESOTONE_URL: server.url })
    expect([code, said]).toEqual([0, expect.stringContaining('Done.')])
    const last = server.asked.at(-1)!
    expect([last.url, last.headers.authorization]).toEqual(['/api/v1/auth/sign-out', 'Bearer made-up'])
    expect(statSync(join(dir, '.env')).mode & 0o777).toBe(0o600)
  })

  it('does not end a token you brought', async () => {
    const server = await listen(filled)
    const { code } = await setup({ RESOTONE_URL: server.url, RESOTONE_SETUP_TOKEN: 'mine' })
    expect(code).toBe(0)
    expect(server.asked.map((request) => request.url)).not.toContain('/api/v1/auth/sign-out')
  })
})
