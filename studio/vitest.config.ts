// Unit tests for code that must behave like a browser (what is pasted in the editor).
// jsdom parses HTML with parse5, which implements the same HTML-standard parsing
// algorithm browsers do — the property a paste test depends on.
//
// Single-file components compile with @vitejs/plugin-vue, so the shell's
// components are mounted with @vue/test-utils. Nuxt's auto-imports are not
// there: a component test stubs the composables it uses as globals.
import { fileURLToPath } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [vue()],
  resolve: {
    alias: {
      '~': fileURLToPath(new URL('./app', import.meta.url)),
      '#components': fileURLToPath(new URL('./app/test/components.ts', import.meta.url)),
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['app/test/clicks.ts'],
    include: ['app/**/*.test.ts', 'server/**/*.test.ts', 'test/**/*.test.ts', 'e2e/**/*.test.ts'],
    // A component test's first mount compiles grundtone's dialogs; on a cold,
    // busy machine that took 5.4 s and 8 s, past vitest's 5 s default
    // (measured 2026-12-21 after a fresh install). Slow, not failing.
    testTimeout: 15_000,
    // `pnpm test:coverage` writes coverage/lcov.info for SonarQube
    // (sonar-project.properties). Only the editor's own code is measured:
    // Nuxt's generated .nuxt/ and the tests themselves are not ours to cover.
    coverage: {
      provider: 'v8',
      reporter: ['lcov', 'text-summary'],
      reportsDirectory: 'coverage',
      include: ['app/**/*.ts', 'server/**/*.ts'],
      exclude: ['**/*.test.ts', '**/*.d.ts'],
    },
  },
})
