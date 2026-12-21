// Technical names made from what a person types. grundtone's slugify does the
// spelling (Danish letters as ae, oe and aa, ß as ss, other accents dropped); what is
// here is only the shape each kind of name has on the server.
import { slugify } from '@grundtone/utils'

/** The longest name of a list or a tag. The API refuses longer ones. */
export const MAX_NAME = 63
/** The longest document slug (content.ValidSlug). */
export const MAX_SLUG = 200

/** A tag in the shape the server stores (^[a-z0-9][a-z0-9_-]*). An underscore
 *  is allowed there, so one that was typed stays. */
export function tagName(text: string): string {
  return text.split('_').map((part) => slugify(part)).filter(Boolean).join('_')
}

/** A list's name proposed from its label: words joined by "_", a letter first. */
export function listName(label: string): string {
  return slugify(label, '_').replace(/^[0-9_]+/, '').slice(0, MAX_NAME)
}

/** A document's slug proposed from its title. The cut may leave a hyphen last. */
export function documentSlug(title: string): string {
  return slugify(title).slice(0, MAX_SLUG).replace(/-+$/, '')
}
