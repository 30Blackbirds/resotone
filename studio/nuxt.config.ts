// Resotone Studio — the editor SPA. It is schema-driven (renders forms + nav
// from GET /api/v1/schema) and theme-agnostic (styled via CSS custom properties
// so grundtone — or any other brand — can be swapped in without touching the
// components; product-grade requirement for the external-CMS track).
export default defineNuxtConfig({
  compatibilityDate: '2025-01-01',
  ssr: false, // admin editor = SPA; no SSR needed
  devtools: { enabled: false },
  // Every screen sits on the desk, grundtone's dotted background (§4.10).
  app: { head: { bodyAttrs: { class: 'desk window-striped' } } },
  css: [
    '@fontsource/inter/400.css',
    '@fontsource/inter/500.css',
    '@fontsource/inter/600.css',
    '@fontsource/space-grotesk/500.css',
    '@fontsource/space-grotesk/600.css',
    '~/assets/grundtone.css',
    '~/assets/editor.css',
    '~/assets/theme.css',
  ],
  // The Studio frames tenant frontends (visual editing), but must never be
  // framed itself: a framed editor could be clickjacked into saving or publishing.
  routeRules: {
    '/**': {
      headers: {
        'Content-Security-Policy': "frame-ancestors 'none'",
        'X-Frame-Options': 'DENY',
        // Mailed links carry their token in the #fragment, which is never sent
        // anywhere; no referrer keeps even the page address to this site.
        'Referrer-Policy': 'no-referrer',
      },
    },
  },
  // Local dev: proxy /api → the Resotone backend so the SPA is same-origin (no
  // CORS). Override the target via RESONANS_DEV_API. Prod serves Studio behind
  // the same origin as the API, so this proxy is dev-only.
  nitro: {
    devProxy: {
      '/api': {
        target: `${process.env.RESONANS_DEV_API || 'http://localhost:3999'}/api`,
        changeOrigin: true,
      },
    },
  },
  runtimeConfig: {
    // 🔴 THE LOGIN SWITCH, AND IT IS A POSITIVE OPT-IN.
    // Server-only: none of this reaches the page. With neither an API address
    // nor an OIDC issuer, dev mode (no login, X-Dev-Tenant). With the API
    // address, the editor signs people in with Resotone's own accounts and
    // every editor call goes through /proxy with the session's token; with an
    // issuer too, single sign-on is offered as well (ADR 0001). Half a
    // configuration is refused at the first request rather than falling back
    // to dev mode.
    //
    // Set from the environment as NUXT_EDITOR_URL, NUXT_EDITOR_API_URL and
    // NUXT_EDITOR_SESSION_SECRET. The NUXT_OIDC_EDITOR_URL, _API_URL and
    // _SESSION_SECRET names from before accounts existed still work. A secret
    // can come from a file instead: its name with _FILE (server/utils/oidc.ts).
    editor: {
      // The editor's public origin, e.g. https://cms.example.com.
      url: '',
      // Where this server reaches the Resotone API (e.g. http://resotone:3000).
      apiUrl: '',
      // Seals the session cookie. At least 32 characters; generate with
      // `openssl rand -base64 32`.
      sessionSecret: '',
      sessionSecretFile: '',
    },
    // Single sign-on, set as NUXT_OIDC_<KEY>, e.g. NUXT_OIDC_ISSUER.
    oidc: {
      issuer: '',
      clientId: '',
      clientSecret: '',
      clientSecretFile: '',
      scopes: 'openid profile email',
      // Earlier names for editor.url, editor.apiUrl and editor.sessionSecret.
      // The redirect URI is <editor url>/auth/callback.
      editorUrl: '',
      apiUrl: '',
      sessionSecret: '',
      sessionSecretFile: '',
      // "1" allows plain-http discovery and token calls. Local provider only.
      allowInsecure: '',
      // "1" makes logout fail, keeping the session, when the provider advertises
      // no end_session_endpoint. For a provider that does offer logout, so a
      // changed discovery document cannot quietly make logout local-only.
      requireProviderLogout: '',
      // RFC 8707 resource indicator for the authorization request, usually the
      // API's audience (RESONANS_JWT_AUDIENCE). Needed where the provider issues
      // a verifiable JWT only for a resource-bound grant (BetterAuth's
      // oauthProvider); leave empty for providers that do not ask for it.
      resource: '',
      // Parameters added to the authorization request when a person is sent to
      // use a second sign-in step (US-R015), written as a query string:
      // "acr_values=mfa". Empty asks for nothing extra.
      secondStepParams: '',
      // The ID token claim, in Unix seconds, that says when the sign-in ends.
      // Studio's session never outlives it. Empty: the provider does not say.
      signInEndsClaim: '',
    },
    public: {
      // The interface language until a person chooses their own: a code from
      // app/i18n/languages.ts. Set with NUXT_PUBLIC_EDITOR_LOCALE.
      editorLocale: 'en',
      // Sentry (SaaS, EU): the DSN is publishable; empty turns Sentry off.
      sentryDsn: process.env.NUXT_PUBLIC_SENTRY_DSN || '',
      sentryEnv: process.env.NUXT_PUBLIC_SENTRY_ENV || 'staging',
      // Resotone backend base URL.
      apiBase: '',
      // Dev-only tenant (sent as X-Dev-Tenant when OIDC is not configured). With
      // OIDC the token supplies the tenant; the API never reads this header
      // when JWT auth is on.
      devTenant: '',
    },
  },
})
