// Stands in for Nuxt's generated '#components' in unit tests: a link is an
// anchor with its address.
import { h, type FunctionalComponent } from 'vue'

export const NuxtLink: FunctionalComponent<{ to?: string }> = (props, { slots }) => h('a', { href: props.to }, slots.default?.())
NuxtLink.props = ['to']
