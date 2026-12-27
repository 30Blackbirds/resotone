// The settings of Studio's server: the page gets no secret (US-R382 AC-9), and
// each one is in the README and in .env.example, where it says which are
// secret (US-R387). The API's own are tested in internal/deploycheck.
import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { beforeAll, describe, expect, it, vi } from 'vitest'

type Block = Record<string, unknown>
const root = join(__dirname, '..', '..')
const read = (path: string) => readFileSync(join(root, path), 'utf8')

let runtimeConfig: Record<string, Block>
beforeAll(async () => {
  vi.stubGlobal('defineNuxtConfig', (c: unknown) => c)
  runtimeConfig = ((await import('../nuxt.config')).default as unknown as { runtimeConfig: Record<string, Block> }).runtimeConfig
})

const envName = (...keys: string[]) => `NUXT_${keys.join('_')}`.replace(/([a-z])([A-Z])/g, '$1_$2').toUpperCase()

/** Every variable the server reads: Nuxt fills runtimeConfig from NUXT_*, and
 *  a few are read as they are. */
function settings(): string[] {
  const names = Object.entries(runtimeConfig).flatMap(([block, keys]) => Object.keys(keys).map((k) => envName(block, k)))
  for (const f of ['studio/nuxt.config.ts', ...sources('studio/server'), ...sources('studio/app')]) {
    for (const m of read(f).matchAll(/process\.env\.([A-Z][A-Z0-9_]+)/g)) names.push(m[1]!)
  }
  return [...new Set(names)].sort()
}

function sources(dir: string): string[] {
  return readdirSync(join(root, dir)).flatMap((f) => {
    const path = `${dir}/${f}`
    if (statSync(join(root, path)).isDirectory()) return sources(path)
    return /\.(ts|vue)$/.test(f) && !f.endsWith('.test.ts') ? [path] : []
  })
}

/** Names compose.yml sets from another one: NUXT_EDITOR_URL from EDITOR_URL. */
function inEnvFile(name: string): string {
  return new RegExp(`^\\s+${name}: \\$\\{([A-Z0-9_]+)`, 'm').exec(read('compose.yml'))?.[1] ?? name
}

const isSecret = (name: string) => /_SECRET$/.test(name)

describe('the settings of the editor server', () => {
  it('give the page no secret', () => {
    expect(Object.keys(runtimeConfig.public!).filter((k) => /secret|password|key|token/i.test(k))).toEqual([])
    expect(settings().filter(isSecret)).toEqual([
      'NUXT_EDITOR_SESSION_SECRET',
      'NUXT_OIDC_CLIENT_SECRET',
      'NUXT_OIDC_SESSION_SECRET',
    ])
  })

  it('can each have a secret from a file', () => {
    const all = settings()
    for (const name of all.filter(isSecret)) expect(all).toContain(`${name}_FILE`)
  })

  it('are in the README and in .env.example, which say which are secret', () => {
    const readme = read('README.md')
    const env = read('.env.example')
    const names = settings().filter((n) => !n.endsWith('_FILE'))
    expect(names.length).toBeGreaterThan(20)
    for (const name of names) {
      const row = new RegExp(`^\\| .${name}. \\| [^|]* \\| (yes|no) \\|`, 'm').exec(readme)
      expect(row?.[1], `${name} in README.md, "Every setting"`).toBe(isSecret(name) ? 'yes' : 'no')
      const line = new RegExp(`((?:^#.*\\n)*)^(?:# )?${inEnvFile(name)}=`, 'm').exec(env)
      expect(line, `${inEnvFile(name)} in .env.example`).not.toBeNull()
      expect(/^# Secret\b/m.test(line![1]!), `${name}: "# Secret" above it in .env.example`).toBe(isSecret(name))
    }
  })
})
