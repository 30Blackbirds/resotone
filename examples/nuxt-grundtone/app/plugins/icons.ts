import { iconRegistry } from '@grundtone/icons'
import { GT_ICON_REGISTRY_KEY } from '@grundtone/vue'

/** Lets `<GTIcon name="…">` find every icon of @grundtone/icons by its name. */
export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.vueApp.provide(GT_ICON_REGISTRY_KEY, iconRegistry)
})
