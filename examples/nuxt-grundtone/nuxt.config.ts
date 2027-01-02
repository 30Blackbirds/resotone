export default defineNuxtConfig({
  compatibilityDate: '2026-12-01',
  modules: ['@grundtone/nuxt', '@resotone/nuxt'],
  css: ['~/assets/site.css'],

  // The content types anybody can read through this site.
  resotone: { types: ['page'] },

  // The colours are in site.css and not in `theme` here, which Grundtone sets after the page is shown.
  // The script sets the chosen theme before the first paint, also when a page comes from a cache.
  grundtone: { themeMode: { inlineScript: true } },

  // Set it with NUXT_PUBLIC_SITE_URL.
  runtimeConfig: { public: { siteUrl: '' } },

  // Resotone itself is at 3000.
  devServer: { port: 3100 },
})
