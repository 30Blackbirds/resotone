// GTButton renders its `as` through Vue's resolveDynamicComponent, so a
// component works there: `<GTButton variant="link" :as="routerLink" to="/x">`
// is a link-styled NuxtLink, with client-side navigation and a real href.
// TODO(grundtone): GTButton types `as` as a string; this cast goes once it
// accepts a component.
import { NuxtLink } from '#components'

export const routerLink = NuxtLink as unknown as string
