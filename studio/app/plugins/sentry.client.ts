// Sentry for the Studio SPA: errors only. The DSN is publishable (not a
// secret); set it per environment with NUXT_PUBLIC_SENTRY_DSN, and empty turns
// Sentry off entirely (e.g. local dev without noise). "Report a problem" in the
// Help menu opens a new issue at the installation's issue address (US-R162),
// so there is no feedback form here.
//
// Traces do not go to Sentry: tracesSampleRate is 0. Each report carries the
// trace id of the last API call as the `trace_id` tag, and the API's server
// span is in that trace (utils/traceContext.ts), so a report leads to it.
// beforeSend scrubs the report first (utils/errorReport.ts).
import * as Sentry from '@sentry/vue'
import { prepareReport } from '~/utils/errorReport'
import { currentTraceId } from '~/utils/traceContext'

export default defineNuxtPlugin((nuxtApp) => {
  const cfg = useRuntimeConfig()
  const dsn = (cfg.public.sentryDsn as string) || ''
  if (!dsn) return

  Sentry.init({
    app: nuxtApp.vueApp,
    dsn,
    environment: (cfg.public.sentryEnv as string) || 'staging',
    tracesSampleRate: 0,
    sendDefaultPii: false,
    beforeSend: (event) =>
      prepareReport(event, currentTraceId() ?? Sentry.getCurrentScope().getPropagationContext().traceId),
  })
})
