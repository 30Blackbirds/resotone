// Browser tests of the key flows, written as Gherkin (e2e/features), one
// scenario per acceptance criterion, tagged with the story (@US-R007) and the
// criterion (@AC-2). playwright-bdd turns them into Playwright tests in
// .features-gen.
//
// There is a project per browser and theme. `pnpm e2e`, which a pull request
// runs, picks Chromium in both themes; `pnpm e2e:full`, which runs every night,
// takes Chromium, Firefox and WebKit. Known gaps (@fail) run in Chromium only.
// Both start the stack (scripts/e2e-stack.sh) unless one is already up, and
// write JUnit to test-results/junit.xml.
import {
  defineConfig,
  devices,
  type PlaywrightTestOptions,
  type PlaywrightWorkerOptions,
  type Project,
} from '@playwright/test'
import { defineBddConfig } from 'playwright-bdd'
import { stack } from './e2e/support/stack'
import type { Options } from './e2e/support/fixtures'

const testDir = defineBddConfig({
  features: 'e2e/features/**/*.feature',
  steps: ['e2e/support/fixtures.ts', 'e2e/steps/**/*.ts'],
  outputDir: '.features-gen',
})

const browsers = [
  ['chromium', devices['Desktop Chrome']],
  ['firefox', devices['Desktop Firefox']],
  ['webkit', devices['Desktop Safari']],
] as const
const themes = ['light', 'dark'] as const

const ci = !!process.env.CI

export default defineConfig<Options>({
  testDir,
  fullyParallel: true,
  forbidOnly: ci,
  retries: ci ? 2 : 1,
  // The stack is one API and one database per installation, and a CI agent runs
  // them beside the browsers: two workers there, and no more.
  workers: ci ? 2 : undefined,
  timeout: 60_000,
  expect: { timeout: 10_000 },
  reporter: [
    ['list'],
    ['junit', { outputFile: 'test-results/junit.xml' }],
    ['html', { open: 'never', outputFolder: 'playwright-report' }],
  ],
  use: {
    baseURL: stack.full.studio,
    // A click or fill that cannot happen fails in 15 s, not at the test's
    // timeout: a scenario of a known gap (@fail) then costs seconds.
    actionTimeout: 15_000,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    locale: 'en-GB',
  },
  projects: browsers.flatMap(([browser, device]) =>
    themes.map(
      (theme): Project<PlaywrightTestOptions & Options, PlaywrightWorkerOptions> => ({
        name: `${browser}-${theme}`,
        // A known gap is missing in every browser: Chromium says so for all.
        grepInvert: browser === 'chromium' ? undefined : /@fail\b/,
        use: { ...device, colorScheme: theme, theme },
      }),
    ),
  ),
  webServer: [
    {
      // Receives the stack's traces, so a scenario can check that the API's
      // span joined the browser's trace (e2e/features/telemetry).
      command: `node e2e/support/otlp-sink.mjs ${new URL(stack.otlp).port}`,
      url: `${stack.otlp}/healthz`,
      reuseExistingServer: true,
      timeout: 10_000,
    },
    {
      command: '../scripts/e2e-stack.sh run',
      url: `${stack.full.studio}/healthz`,
      reuseExistingServer: true,
      // A cold run builds the API, the fakes and Studio first.
      timeout: 600_000,
      stdout: 'pipe',
      gracefulShutdown: { signal: 'SIGTERM', timeout: 30_000 },
      // The API and Studio export traces to the sink; a short batch delay lets
      // a scenario see them within seconds. A stack that was already up does not
      // get these, and the trace scenario then says so.
      env: {
        OTEL_EXPORTER_OTLP_ENDPOINT: stack.otlp,
        OTEL_BSP_SCHEDULE_DELAY: '200',
        OTEL_RESOURCE_ATTRIBUTES: 'deployment.environment.name=ci',
      },
    },
  ],
})
