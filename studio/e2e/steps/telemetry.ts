// The trace context between the browser and the API: what the page sends, and
// what the stack exported to the OTLP sink (e2e/support/otlp-sink.mjs).
import { expect, type Request } from '@playwright/test'
import { Then, When, type World } from '../support/fixtures'
import { stack } from '../support/stack'

const TRACEPARENT = /^00-([0-9a-f]{32})-([0-9a-f]{16})-01$/

/** A call to Studio's own API: through /proxy, or the API served beside it. */
function isApiCall(req: Request, studio: string): boolean {
  const url = new URL(req.url())
  return url.origin === new URL(studio).origin && /^\/(proxy\/)?api\//.test(url.pathname)
}

function apiCalls(world: World): Request[] {
  return world.requests.filter((r) => isApiCall(r, world.installation.studio))
}

When('I open my project in the editor', async ({ page, world }) => {
  const { project } = world.workspace('I')
  page.on('request', (r) => world.requests.push(r))
  const loaded = page.waitForResponse((r) => isApiCall(r.request(), world.installation.studio) && r.ok())
  await page.getByRole('main').getByText(project.name).click()
  await expect(page).toHaveURL(/\/content/)
  await loaded
})

Then('every call to the API carried a valid traceparent', async ({ world }) => {
  const calls = apiCalls(world)
  expect(calls.length).toBeGreaterThan(0)
  for (const call of calls) {
    expect(await call.headerValue('traceparent'), call.url()).toMatch(TRACEPARENT)
  }
})

Then('no other origin got a traceparent', async ({ world }) => {
  const studio = new URL(world.installation.studio).origin
  for (const r of world.requests.filter((r) => new URL(r.url()).origin !== studio)) {
    expect(await r.headerValue('traceparent'), r.url()).toBeNull()
  }
})

/** Whether the sink holds an export that matches the query. */
async function exported(query: Record<string, string>): Promise<boolean> {
  const res = await fetch(`${stack.otlp}/spans?${new URLSearchParams(query)}`)
  return ((await res.json()) as { found: boolean }).found
}

Then('the API recorded a span in the trace of that call', async ({ world }) => {
  const call = apiCalls(world).find((r) => r.url().includes('/api/v1/'))
  if (!call) throw new Error('no call to /api/v1 was made')
  const [, trace = '', parent = ''] = TRACEPARENT.exec((await call.headerValue('traceparent')) ?? '') ?? []
  const hint = 'Nothing arrived at the OTLP sink. A stack started before this run exports nowhere: '
    + 'stop it (scripts/e2e-stack.sh down) and run again.'
  // Studio's server span is the child of the browser's span ...
  await expect
    .poll(() => exported({ trace, parent, service: 'resotone-studio' }), { message: hint, timeout: 20_000 })
    .toBe(true)
  // ... and the API's server span is in the same trace.
  await expect
    .poll(() => exported({ trace, service: 'resotone', not: 'resotone-studio' }), { timeout: 20_000 })
    .toBe(true)
})
