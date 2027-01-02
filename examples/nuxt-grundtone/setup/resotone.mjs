// Starts Resotone on this computer with the compose file of its repository, and gives you a link
// to sign in with. Needs Docker.
//
//   npm run resotone                        this folder is still in the repository
//   npm run resotone -- ../path/to/resotone   it is somewhere else
//
// Run it again to start it again. Stop it with the command it ends with.
import { execFileSync } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import process from 'node:process'
import { fileURLToPath } from 'node:url'

const here = fileURLToPath(new URL('..', import.meta.url))
const repository = resolve(process.argv[2] ?? join(here, '../..'))
if (!existsSync(join(repository, 'compose.yml'))) {
  console.error(`There is no compose.yml in ${repository}. Give the folder of your copy of https://github.com/30Blackbirds/resotone`)
  process.exit(1)
}

// The passwords of this installation. They are made once, and git does not see the file.
const settings = join(here, '.env.resotone')
if (!existsSync(settings)) {
  const secrets = ['POSTGRES_PASSWORD', 'RESONANS_APP_PASSWORD', 'EDITOR_SESSION_SECRET', 'RESONANS_PREVIEW_SECRET']
  const lines = [
    ...secrets.map((name) => `${name}=${randomBytes(24).toString('hex')}`),
    'RESONANS_DEFAULT_LOCALE=en',
    'RESONANS_VERSION=nuxt-grundtone', // the tag of the images it builds
  ]
  writeFileSync(settings, `${lines.join('\n')}\n`, { mode: 0o600 })
}

// A name of its own, so another Resotone on this computer is left alone.
const compose = ['compose', '--project-name', 'nuxt-grundtone', '--env-file', settings, '--file', join(repository, 'compose.yml')]
const docker = (...args) => execFileSync('docker', [...compose, ...args], { stdio: 'inherit' })
const admin = (...args) => execFileSync('docker', [...compose, 'exec', '-T', 'api', '/app/resotone', 'admin', ...args], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] })

try {
  docker('up', '--detach', '--build', '--wait', 'api', 'studio')
  // Only the first time: the sign-in link is for the first person, who can invite the others.
  if (!/^SIGNED_UP=/m.test(readFileSync(settings, 'utf8'))) {
    admin('org-create', '--name', 'Example', '--slug', 'example')
    admin('project-create', '--org', 'example', '--name', 'Website')
    const link = admin('invite', '--org', 'example', '--email', 'you@example.com', '--role', 'owner')
    writeFileSync(settings, 'SIGNED_UP=1\n', { flag: 'a' })
    console.log(`\nChoose a name and a password here. Your email is you@example.com.\n\n${link.match(/^https?:.*$/m)[0]}\n`)
  }
  console.log(`Resotone is running. Stop it with:\n\n  docker ${compose.map((a) => (a.includes(' ') ? `"${a}"` : a)).join(' ')} stop\n`)
} catch (error) {
  console.error(error.stderr || error.message)
  process.exitCode = 1
}
