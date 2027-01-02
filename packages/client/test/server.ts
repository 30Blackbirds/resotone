// The real server on an empty project, and what an editor would do in it.
import { execFileSync, spawn } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { createServer, type AddressInfo } from 'node:net'
import { join } from 'node:path'

export const REPO = join(import.meta.dirname, '../../..')

export async function freePort(): Promise<number> {
  const probe = createServer()
  await new Promise<void>((done) => probe.listen(0, '127.0.0.1', done))
  const { port } = probe.address() as AddressInfo
  await new Promise((done) => probe.close(done))
  return port
}

/** A database of its own on the cluster of RESONANS_TEST_DB_URL, owned by a role that row level security applies to. */
function makeDatabase() {
  const cluster = process.env.RESONANS_TEST_DB_URL
  // Not a skip: a run without the server would prove nothing and look green.
  if (!cluster) throw new Error('RESONANS_TEST_DB_URL is not set. See CONTRIBUTING.md, "The packages"')
  const name = `resotone_packages_${randomUUID().replaceAll('-', '')}`
  const password = randomUUID()
  const psql = (...commands: string[]) => execFileSync('psql', ['-qX', '-v', 'ON_ERROR_STOP=1', '-d', cluster, ...commands.flatMap((c) => ['-c', c])], { stdio: 'pipe' })
  psql(`create role ${name} login password '${password}' nosuperuser nobypassrls`, `create database ${name} owner ${name}`)
  const url = Object.assign(new URL(cluster), { username: name, password, pathname: `/${name}` }).href
  return { url, drop: () => psql(`drop database ${name} with (force)`, `drop role ${name}`) }
}

/** Builds the server into `dir` and starts it on a new database. */
export async function startServer(dir: string) {
  const program = join(dir, 'resotone')
  execFileSync('go', ['build', '-o', program, './cmd/resotone'], { cwd: REPO, stdio: 'inherit' })

  const database = makeDatabase()
  const port = await freePort()
  const url = `http://127.0.0.1:${port}`
  let log = ''
  const env = {
    PATH: process.env.PATH,
    NODE_ENV: 'development',
    HOST: '127.0.0.1',
    PORT: String(port),
    PUBLIC_URL: url,
    DATABASE_URL: database.url,
    RESONANS_DEV_AUTH: '1',
    RESONANS_EDITOR_URL: 'http://localhost:8080',
    RESONANS_PREVIEW_SECRET: randomUUID(),
    RESONANS_DEFAULT_LOCALE: 'en',
  }
  const server = spawn(program, { cwd: dir, env })
  for (const out of [server.stdout, server.stderr]) out.on('data', (text) => (log += text))
  const stop = () => {
    server.kill()
    database.drop()
  }
  for (let tries = 0; !(await fetch(`${url}/readyz`).then((r) => r.ok, () => false)); tries++) {
    if (server.exitCode !== null || tries === 300) {
      stop()
      throw new Error(`the server did not start:\n${log}`)
    }
    await new Promise((done) => setTimeout(done, 100))
  }

  const project = randomUUID()
  /** A command of the server's own, as whoever runs the installation gives it. */
  const admin = (...args: string[]) => execFileSync(program, ['admin', ...args], { cwd: dir, env, encoding: 'utf8' })

  /** A call to the management API as the developer of the project. */
  async function edit<T = Record<string, unknown>>(method: string, path: string, body?: object): Promise<T> {
    const form = body instanceof FormData
    const answer = await fetch(`${url}/api/v1/${path}`, {
      method,
      headers: { 'X-Dev-Tenant': project, ...(!form && { 'Content-Type': 'application/json' }) },
      ...(body && { body: form ? body : JSON.stringify(body) }),
    })
    const text = await answer.text()
    if (!answer.ok) throw new Error(`${method} ${path} answered ${answer.status}: ${text}`)
    return (text ? JSON.parse(text) : {}) as T
  }

  /** Makes a page, or an entry of another type, and publishes it. */
  async function publish(slug: string, body: object, { type = 'page', folderId }: { type?: string; folderId?: string } = {}): Promise<string> {
    const { id } = await edit<{ id: string }>('POST', 'documents', { type, title: slug, slug, body, ...(folderId && { folderId }) })
    await edit('POST', `documents/${id}/publish`, {})
    return id
  }

  /** Changes the draft of a page. */
  async function change(id: string, what: object) {
    const { version } = await edit<{ version: number }>('GET', `documents/${id}/draft`)
    await edit('PUT', `documents/${id}/draft`, { ...what, baseVersion: version })
  }

  /** Publishes a page, and then again at another address. */
  async function move(from: string, to: string, body: object, of?: { type?: string }) {
    const id = await publish(from, body, of)
    await change(id, { slug: to })
    await edit('POST', `documents/${id}/publish`, {})
  }

  /** The preview token Studio makes for a page. */
  const token = async (slug: string, type = 'page') => (await edit<{ token: string }>('POST', 'preview-token', { type, slug })).token

  /** What a site is started with: new keys, and the two addresses. */
  async function settings(studio: string) {
    const key = async (access: string) => (await edit<{ key: string }>('POST', 'api-keys', { name: access, access })).key
    return { PATH: process.env.PATH!, RESOTONE_URL: url, RESOTONE_TOKEN: await key('published'), RESOTONE_PREVIEW_TOKEN: await key('preview'), RESOTONE_STUDIO: studio }
  }
  return { url, project, admin, edit, publish, change, move, token, settings, stop }
}
