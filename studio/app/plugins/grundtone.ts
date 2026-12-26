// What Studio gives every grundtone component: the look of its dialogs with the
// name of their close button, and its icons. The icons come from a registry the
// app provides. Only the icons Studio's grundtone components use are in it
// (utils/icons.ts), so the rest stay out of the bundle.
import { GT_DIALOG_DEFAULTS_KEY, GT_ICON_REGISTRY_KEY } from '@grundtone/vue'
import { dialogDefaults } from '~/utils/grundtoneTexts'
import { STUDIO_ICONS } from '~/utils/icons'

export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.vueApp.provide(GT_ICON_REGISTRY_KEY, STUDIO_ICONS)
  nuxtApp.vueApp.provide(GT_DIALOG_DEFAULTS_KEY, dialogDefaults(useT().t))
})
