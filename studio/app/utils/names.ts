// Technical names made from what a person types. grundtone's slugify does the
// spelling (Danish letters as ae, oe and aa, ß as ss, other accents dropped); what is
// here is only the shape each kind of name has on the server.
import { slugify } from '@grundtone/utils'

/** The longest name of a list or a tag. The API refuses longer ones. */
export const MAX_NAME = 63
/** The name of a component or a field: a letter, then letters, digits or
 *  underscores, at most 64 (the API checks the same). */
export const TECHNICAL_NAME = /^[A-Za-z][A-Za-z0-9_]{0,63}$/
/** The name of a global component, which a site may put in an address: dashes
 *  too. */
export const GLOBAL_NAME = /^[A-Za-z][A-Za-z0-9_-]{0,63}$/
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

/** A component name as a tab says it: words split at "_", "-" and at a capital
 *  after a small letter, the first word capitalised, an all-capital word kept
 *  ("SEO_defaults" is "SEO defaults", "mainMenu" is "Main menu"). */
export function tabLabel(name: string): string {
  const words = name
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .split(/[-_\s]+/)
    .filter(Boolean)
    .map((w, i) => (w.length > 1 && w === w.toUpperCase() ? w : i === 0 ? w : w.toLowerCase()))
  const first = words[0] ?? ''
  words[0] = first.charAt(0).toUpperCase() + first.slice(1)
  return words.join(' ')
}
