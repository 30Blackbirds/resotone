// Studio wears the installation's colours on every screen, the sign-in screens
// included (US-R384). The theme is public, so it is read before anyone signs
// in: through the editor's server when sign-in is on (/auth/theme), straight
// from the API in dev mode. A failure keeps the default theme; it never stops
// Studio from starting.
import { applyTheme, type InstallationTheme } from '~/utils/theme'
import { traceHeaders } from '~/utils/traceContext'

export default defineNuxtPlugin(async () => {
  // Light unless the page says dark: Studio does not follow the OS (theme.css),
  // and without data-theme grundtone's own tokens would.
  document.documentElement.dataset.theme ??= 'light'
  const base = (useRuntimeConfig().public.apiBase as string) || ''
  try {
    const theme = await $fetch<{ theme: InstallationTheme }>('/auth/theme').catch((e: { statusCode?: number }) => {
      if (e?.statusCode !== 404) throw e
      const url = `${base}/api/v1/installation/theme`
      return $fetch<{ theme: InstallationTheme }>(url, { headers: traceHeaders(url) })
    })
    applyTheme(theme.theme)
  } catch {
    // The defaults in theme.css stay.
  }
})
