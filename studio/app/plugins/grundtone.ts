// Grundtone's icons come from a registry the app provides. Only the icons
// Studio's grundtone components use are in it (utils/icons.ts), so the rest
// stay out of the bundle.
import { GT_ICON_REGISTRY_KEY } from '@grundtone/vue'
import { STUDIO_ICONS } from '~/utils/icons'

export { STUDIO_ICONS }

export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.vueApp.provide(GT_ICON_REGISTRY_KEY, STUDIO_ICONS)
})
