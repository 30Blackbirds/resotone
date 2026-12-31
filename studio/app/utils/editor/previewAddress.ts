// The addresses the editor shows the project's site from (US-R311), and which
// of them a person picked (US-R312). The choice is their own, kept in this
// browser per project, and never changes the project's settings.
import { encodeSlug } from '~/utils/editor/folders'

export interface PreviewAddress {
  name: string
  url: string
}

const key = (project: string) => `resotone.previewAddress.${project}`

/** The chosen address, or the first one, also when the chosen one is gone;
 *  null with none. */
export function chosenAddress<A extends PreviewAddress>(addresses: A[], project: string, store: Storage | null = globalThis.localStorage ?? null): A | null {
  if (!addresses.length) return null
  const name = store?.getItem(key(project))
  return addresses.find((a) => a.name === name) ?? addresses[0]!
}

export function chooseAddress(name: string, project: string, store: Storage | null = globalThis.localStorage ?? null): void {
  store?.setItem(key(project), name)
}

/** The page's path on the site: "/" for the page the project opens on. */
export const sitePath = (slug: string, home: boolean) => (home ? '/' : `/${slug}`)

/** The address with the page filled in. Every value is URL-encoded, so a slug
 *  cannot add parameters; the slashes of a page in a folder stay where they are
 *  parts of the address. The token goes only where the address asks for it. */
export function fillAddress(url: string, v: { path: string; type: string; slug: string; locale: string; token: string }): string {
  const query = url.indexOf('?')
  return url
    .replace(/\{path\}/g, (_, at: number) => {
      if (query >= 0 && at > query) return encodeURIComponent(v.path)
      const path = encodeSlug(v.path)
      return url[at - 1] === '/' ? path.slice(1) : path
    })
    .replaceAll('{type}', encodeURIComponent(v.type))
    .replaceAll('{slug}', encodeSlug(v.slug))
    .replaceAll('{locale}', encodeURIComponent(v.locale))
    .replaceAll('{token}', encodeURIComponent(v.token))
}

/** The site an address is of, without the page and the token: its front page,
 *  as visitors see it. Nothing when the address is no web address. */
export function siteOf(url?: string): { host: string; href: string } | null {
  const site = URL.parse(url ?? '')
  return site && /^https?:$/.test(site.protocol) ? { host: site.host, href: `${site.origin}/` } : null
}

/** Whether the address can show one page and not another. */
export const namesPage = (url: string) => /\{(path|slug)\}/.test(url)

/** Why an address cannot be saved. The server has the last word. */
export type AddressProblem = 'name_required' | 'name_taken' | 'no_token' | 'not_https' | 'invalid_url'

const LOCAL = /^http:\/\/(localhost|127\.0\.0\.1)([:/?]|$)/i

/** What is wrong with each address, in their order; '' for nothing. */
export function addressProblems(all: PreviewAddress[]): { name: AddressProblem | ''; url: AddressProblem | '' }[] {
  const names = all.map((a) => a.name.trim().toLowerCase())
  return all.map((a, i) => {
    const url = a.url.trim()
    return {
      name: !names[i] ? 'name_required' : names.indexOf(names[i]!) < i ? 'name_taken' : '',
      url: !/^https:\/\//i.test(url) && !LOCAL.test(url) ? 'not_https' : !url.includes('{token}') ? 'no_token' : '',
    }
  })
}
