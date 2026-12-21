// Sentry (SaaS, EU region) for the Studio SPA: error capture only. The DSN is
// publishable (not a secret); override per environment via
// NUXT_PUBLIC_SENTRY_DSN, empty = Sentry disabled entirely (e.g. local dev
// without noise). "Report a problem" in the Help menu opens a new issue at the
// installation's issue address (US-R162), so there is no feedback form here.
//
// NOTE: this is the BROWSER SDK for our actual stack (Nuxt SPA). The Go
// backend has sentry-go of its own.
import * as Sentry from '@sentry/vue'

export default defineNuxtPlugin((nuxtApp) => {
  const cfg = useRuntimeConfig()
  const dsn = (cfg.public.sentryDsn as string) || ''
  if (!dsn) return

  Sentry.init({
    app: nuxtApp.vueApp,
    dsn,
    environment: (cfg.public.sentryEnv as string) || 'staging',
  })
})
