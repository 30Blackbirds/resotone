import { join } from 'node:path'
import { defineConfig } from 'vitest/config'

// Studio's test data, loaded by Node.js itself: vite would look for the tsconfig that only an
// installed Studio has.
const server = { deps: { external: [/\/studio\/test\//] } }

// The files in examples/ have nothing installed beside them, so they take Vue from here.
const alias = { vue: join(import.meta.dirname, 'node_modules/vue') }

export default defineConfig({
  test: {
    projects: [
      // Beside the code, and without a server.
      { test: { name: 'unit', include: ['*/src/**/*.test.ts', 'starters/example/{address,setup,text}.test.ts'], server }, resolve: { alias } },
      // The package as it is published, against the real server. It builds both first.
      {
        test: {
          name: 'packed',
          include: ['*/test/**/*.test.ts'],
          testTimeout: 60_000,
          hookTimeout: 300_000,
          server,
        },
      },
      // The sites of Getting started, which are made with the newest versions on npm. Every night.
      { test: { name: 'starters', include: ['starters/*.test.ts'], testTimeout: 60_000, hookTimeout: 600_000, server } },
      // The starter site in examples/, built and used.
      { test: { name: 'example', include: ['starters/example/site.test.ts'], testTimeout: 60_000, hookTimeout: 600_000, server } },
    ],
    // `pnpm test:coverage` writes coverage/lcov.info for SonarQube (sonar-project.properties).
    coverage: {
      provider: 'v8',
      reporter: ['lcov', 'text-summary'],
      reportsDirectory: 'coverage',
      include: ['*/src/**/*.ts'],
      exclude: ['**/*.test.ts', '**/*.d.ts'],
    },
  },
})
