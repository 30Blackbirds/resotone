import { defineConfig } from 'vitest/config'

// Studio's test data, loaded by Node.js itself: vite would look for the tsconfig that only an
// installed Studio has.
const server = { deps: { external: [/\/studio\/test\//] } }

export default defineConfig({
  test: {
    projects: [
      // Beside the code, and without a server.
      { test: { name: 'unit', include: ['*/src/**/*.test.ts'], server } },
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
