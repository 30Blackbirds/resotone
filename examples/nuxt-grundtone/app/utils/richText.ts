import type { Link } from '@resotone/nuxt'
import type { PortableTextVueComponents } from '@portabletext/vue'
import { h } from 'vue'
import { addressOf, hrefOf, type Language } from '../../shared/utils/languages'

/** How the parts of a rich text are drawn that are not as `@portabletext/vue` draws them. */
export function richTextParts(language: Language): Partial<PortableTextVueComponents> {
  return {
    marks: {
      link: ({ value }, { slots }) => {
        const { page, href, newTab } = value as unknown as Link
        return h('a', { href: page ? addressOf(page.slug, language) : hrefOf(href ?? '', language), ...(newTab && { target: '_blank', rel: 'noopener' }) }, slots.default?.())
      },
    },
    block: {
      // The page has its h1 already.
      h1: (_, { slots }) => h('h2', slots.default?.()),
      code: (_, { slots }) => h('pre', slots.default?.()),
    },
    // What this site does not know is left out.
    unknownType: () => null,
  }
}
