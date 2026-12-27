// Where the browser-test stack listens. The ports are written once, in
// scripts/e2e-stack.env, which the stack script reads too; an environment
// variable of the same name wins, as it does there.
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const file = fileURLToPath(new URL('../../../scripts/e2e-stack.env', import.meta.url))

/** KEY=VALUE lines; blank lines and # comments are skipped. */
export function parseEnvFile(text: string): Record<string, string> {
  const out: Record<string, string> = {}
  for (const line of text.split('\n')) {
    const trimmed = line.trim()
    if (!trimmed || trimmed.startsWith('#')) continue
    const eq = trimmed.indexOf('=')
    if (eq > 0) out[trimmed.slice(0, eq)] = trimmed.slice(eq + 1)
  }
  return out
}

const ports = { ...parseEnvFile(readFileSync(file, 'utf8')), ...process.env } as Record<string, string>
const port = (key: string): string => {
  const value = ports[key]
  if (!value) throw new Error(`${key} is not set in scripts/e2e-stack.env or the environment`)
  return value
}

/** One Resotone installation: its editor and its API. */
export interface Installation {
  studio: string
  api: string
}

const fullApi = `http://127.0.0.1:${port('E2E_API_PORT')}`

export const stack = {
  /** Sends mail and offers single sign-on. */
  full: { studio: `http://localhost:${port('E2E_STUDIO_PORT')}`, api: fullApi } as Installation,
  /** The same with a sign-in provider that does not answer (US-R382). */
  down: { studio: `http://localhost:${port('E2E_STUDIO_DOWN_PORT')}`, api: fullApi } as Installation,
  /** Sends no mail and offers no single sign-on. */
  bare: { studio: `http://localhost:${port('E2E_STUDIO_BARE_PORT')}`, api: `http://127.0.0.1:${port('E2E_API_BARE_PORT')}` } as Installation,
  /** Has single sign-on and requires a second sign-in step (US-R015). */
  strict: { studio: `http://localhost:${port('E2E_STUDIO_STRICT_PORT')}`, api: `http://127.0.0.1:${port('E2E_API_STRICT_PORT')}` } as Installation,
  /** The mail sink, the OpenID Connect provider and the control endpoint. */
  fake: `http://127.0.0.1:${port('E2E_FAKE_HTTP_PORT')}`,
  /** The OTLP receiver the API and Studio export traces to (e2e/support/otlp-sink.mjs). Not in
   *  scripts/e2e-stack.env: only Playwright starts it, so it has a default here. */
  otlp: `http://127.0.0.1:${ports.E2E_OTLP_PORT || '4399'}`,
}
