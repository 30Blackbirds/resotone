// Fills a project in Resotone with what this site shows, and writes the keys it reads with to .env.
//
//   npm run setup
//
// It asks for your email and password in Resotone, and keeps neither. It needs a person who may
// change the content model (admin of the project), as no API key may. Sign in with a provider of
// your own? Then set RESOTONE_SETUP_TOKEN to your access token instead.
import { appendFile, chmod, readFile } from 'node:fs/promises'
import process from 'node:process'
import { createInterface } from 'node:readline'
import { Writable } from 'node:stream'
import { resotoneAddress } from './address.mjs'
import sample from './sample.json' with { type: 'json' }
import { setUp } from './content.mjs'

const ENV = new URL('../.env', import.meta.url)
try {
  process.loadEnvFile(ENV)
} catch {
  // There is none yet. This program writes it.
}
const { RESOTONE_URL = 'http://localhost:3000', RESOTONE_STUDIO = 'http://localhost:8080', SITE_URL = 'http://localhost:3100' } = process.env

let token = process.env.RESOTONE_SETUP_TOKEN
let signedIn = false
let project

async function api(method, path, body) {
  const isForm = body instanceof FormData
  const answer = await fetch(new URL(`/api/v1/${path}`, RESOTONE_URL), {
    method,
    redirect: 'manual', // followed, it could take the password or the token to another server
    headers: {
      ...(token && { Authorization: `Bearer ${token}` }),
      ...(project && { 'X-Resotone-Project': project }),
      ...(body && !isForm && { 'Content-Type': 'application/json' }),
    },
    body: isForm ? body : body && JSON.stringify(body),
  }).catch(() => {
    throw new Error(`Resotone does not answer at ${RESOTONE_URL}. Is it running? Another address goes in RESOTONE_URL.`)
  })
  if (answer.status >= 300 && answer.status < 400) {
    throw new Error(`${RESOTONE_URL} sends on to ${answer.headers.get('location')}. Nothing was sent there. Put the address Resotone itself answers at in RESOTONE_URL.`)
  }
  const text = await answer.text()
  const json = text.startsWith('{') ? JSON.parse(text) : {}
  if (answer.ok) return json
  throw Object.assign(new Error(`${method} ${path} answered ${answer.status}: ${json.error ?? text}`), { status: answer.status, body: json })
}

/** Asks in the terminal. A hidden answer is not shown while it is typed. */
function terminal() {
  let hidden = false
  const output = new Writable({ write: (text, _, done) => (hidden || process.stdout.write(text), done()) })
  const input = createInterface({ input: process.stdin, output, terminal: process.stdin.isTTY })
  const lines = input[Symbol.asyncIterator]()
  return {
    async ask(question, { secret = false } = {}) {
      process.stdout.write(question)
      hidden = secret
      const { value = '' } = await lines.next()
      if (secret) process.stdout.write('\n')
      hidden = false
      return value.trim()
    },
    close: () => input.close(),
  }
}

async function signIn({ ask }) {
  const email = await ask('Your email in Resotone: ')
  const password = await ask('Password: ', { secret: true })
  const answer = await api('POST', 'auth/sign-in', { email, password })
  if (answer.token) return answer.token
  const code = await ask('Code from your app: ')
  return (await api('POST', 'auth/second-step', { token: answer.secondStep.token, code })).token
}

async function chooseProject({ ask }) {
  const { orgs } = await api('GET', 'me')
  const projects = orgs.flatMap((org) => org.projects.map(({ id, name }) => ({ id, name: `${org.name} / ${name}` })))
  if (!projects.length) throw new Error('You have no project yet. Make one in Studio first.')
  const wanted = process.env.RESOTONE_PROJECT
  if (wanted) return wanted
  if (projects.length === 1) return projects[0].id
  projects.forEach(({ name }, i) => console.log(`  ${i + 1}  ${name}`))
  const chosen = projects[Number(await ask('Which project, by number? ')) - 1]
  if (!chosen) throw new Error('There is no project with that number.')
  return chosen.id
}

/** Makes the two keys the site reads with. A line that is in .env already stays. */
async function writeEnv() {
  const before = await readFile(ENV, 'utf8').catch(() => '')
  const made = new Date().toISOString().slice(0, 19)
  const key = async (access) => (await api('POST', 'api-keys', { name: `Site, ${access}, ${made}`, access })).key
  const lines = []
  for (const [name, value] of [
    ['RESOTONE_URL', () => RESOTONE_URL],
    ['RESOTONE_STUDIO', () => RESOTONE_STUDIO],
    ['RESOTONE_TOKEN', () => key('published')],
    ['RESOTONE_PREVIEW_TOKEN', () => key('preview')],
  ]) {
    if (!new RegExp(`^${name}=.`, 'm').test(before)) lines.push(`${name}=${await value()}`)
  }
  if (!lines.length) return
  await appendFile(ENV, `${before && !before.endsWith('\n') ? '\n' : ''}${lines.join('\n')}\n`, { mode: 0o600 })
  await chmod(ENV, 0o600) // the mode above is for a new file only
  console.log('  added  the addresses and keys to .env')
}

const input = terminal()
try {
  resotoneAddress(RESOTONE_URL, { allowHttp: process.env.RESOTONE_ALLOW_HTTP === '1' })
  if (!token) {
    token = await signIn(input)
    signedIn = true
  }
  project = await chooseProject(input)
  await setUp(api, sample, { siteUrl: new URL(SITE_URL).origin })
  await writeEnv()
  console.log('\nDone. Start the site with: npm run dev')
} catch (error) {
  console.error(`\n${error.message}`)
  if (error.status === 403) console.error('Setup needs an admin of the project, as it adds to the content model.')
  process.exitCode = 1
} finally {
  input.close()
  // A token you brought is yours to end.
  if (signedIn) await api('POST', 'auth/sign-out').catch((error) => console.error(`You may still be signed in: ${error.message}`))
}
