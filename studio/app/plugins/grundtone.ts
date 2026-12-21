// What Studio gives every grundtone component: the look of its dialogs, and
// its icons. The icons come from a registry the app provides. Only the icons
// Studio's grundtone components use are in it (utils/icons.ts), so the rest
// stay out of the bundle.
import { GT_DIALOG_DEFAULTS_KEY, GT_ICON_REGISTRY_KEY, type DialogDefaults } from '@grundtone/vue'
import { STUDIO_ICONS } from '~/utils/icons'

/** Every dialog is a window on the desk (redesign §4.10). */
const DIALOGS: DialogDefaults = { variant: 'window', closePosition: 'start', titleAlign: 'center', transition: 'rise' }

export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.vueApp.provide(GT_ICON_REGISTRY_KEY, STUDIO_ICONS)
  nuxtApp.vueApp.provide(GT_DIALOG_DEFAULTS_KEY, DIALOGS)
})
