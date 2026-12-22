// Starts OpenTelemetry for the editor's server and gives each request to its
// own routes a server span (server/utils/telemetry.ts). With no OTLP endpoint
// configured nothing is exported, but the trace context still passes through.
import { RuntimeNodeInstrumentation } from '@opentelemetry/instrumentation-runtime-node'
import { envDetector, resourceFromAttributes } from '@opentelemetry/resources'
import { NodeSDK } from '@opentelemetry/sdk-node'

export default defineNitroPlugin((nitroApp) => {
  usePropagator()
  if (exportEnabled()) {
    const sdk = new NodeSDK({
      // Defaults; OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES win (envDetector).
      resource: resourceFromAttributes({
        'service.name': SERVICE_NAME,
        'service.version': process.env.RESONANS_STUDIO_VERSION || 'dev',
      }),
      resourceDetectors: [envDetector],
      instrumentations: [new RuntimeNodeInstrumentation()],
    })
    sdk.start()
    nitroApp.hooks.hook('close', () => sdk.shutdown())
  }

  nitroApp.hooks.hook('request', (event) => {
    event.context.otel = startServerRequest(event.method, event.path, getRequestHeaders(event))
  })
  // An error ends the span with the error's status; afterResponse ends it
  // otherwise. Whichever comes first wins.
  nitroApp.hooks.hook('error', (error, { event }) => {
    endServerRequest(event?.context.otel, (error as { statusCode?: number }).statusCode ?? 500)
  })
  nitroApp.hooks.hook('afterResponse', (event) => {
    endServerRequest(event.context.otel, getResponseStatus(event))
  })
})
