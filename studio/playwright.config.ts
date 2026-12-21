// Browser tests: acceptance criteria written as Gherkin (e2e/features), one
// scenario per criterion, tagged with the story (@US-R007) and the criterion
// (@AC-2). playwright-bdd turns them into Playwright tests in .features-gen.
//
// Every scenario runs in Chromium, Firefox and WebKit, each in the light and
// the dark theme. `pnpm e2e` starts the stack (scripts/e2e-stack.sh) unless
// one is already up, and writes JUnit to test-results/junit.xml.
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
        use: { ...device, colorScheme: theme, theme },
      }),
    ),
  ),
  webServer: {
    command: '../scripts/e2e-stack.sh run',
    url: `${stack.full.studio}/healthz`,
    reuseExistingServer: true,
    // A cold run builds the API, the fakes and Studio first.
    timeout: 600_000,
    stdout: 'pipe',
    gracefulShutdown: { signal: 'SIGTERM', timeout: 30_000 },
  },
})
