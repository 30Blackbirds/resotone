// Grundtone's icons come from a registry the app provides. Only the icons
// Studio's grundtone components use are in it, so the rest stay out of the
// bundle: GTPasswordInput's show/hide toggle needs eye and eye-off.
import { iconRegistry } from '@grundtone/icons'
import { GT_ICON_REGISTRY_KEY } from '@grundtone/vue'

export const STUDIO_ICONS = {
  eye: iconRegistry.eye,
  'eye-off': iconRegistry['eye-off'],
}

export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.vueApp.provide(GT_ICON_REGISTRY_KEY, STUDIO_ICONS)
})
