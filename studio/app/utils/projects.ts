// The projects overview's cards and what creating a project asks for (US-R040,
// US-R043), without the components, so each rule has its own test.
import { errorCode, type Translate } from '~/utils/shell'

/** What a card says of a project; the API leaves out what it does not know. */
export interface ProjectSummary {
  /** The host of the site, '' before the project has a preview URL. */
  domain: string
  locales: string[]
  documents: number
  updatedAt: string
}

export type ProjectSort = 'updated' | 'name'

/** The projects by name, or with the last changed first. Those with no known
 *  change come last, by name. */
export function sortProjects<P extends { id: string; name: string }>(
  projects: P[],
  by: ProjectSort,
  summaries: ReadonlyMap<string, ProjectSummary>,
): P[] {
  const at = (p: P) => Date.parse(summaries.get(p.id)?.updatedAt ?? '') || 0
  return projects.toSorted((a, b) => (by === 'updated' ? at(b) - at(a) : 0) || a.name.localeCompare(b.name))
}

/** The lines of a card under the project's name. */
export function summaryLines(t: Translate, ago: (iso: string) => string, s: ProjectSummary): string[] {
  return [
    s.domain,
    [s.documents === 1 ? t('{n} document', { n: 1 }) : t('{n} documents', { n: s.documents }), s.locales.join(', ')].filter(Boolean).join(' · '),
    t('Updated {when}', { when: ago(s.updatedAt) }),
  ].filter(Boolean)
}

/** Why what was typed as a project's languages cannot be used. */
export const languageCodesOnly = (t: Translate) => t('Use language codes such as da or en-GB, with commas between, at most 50.')

/** Which field of a project the API refused, and why; null when the refusal is
 *  about something else. */
export function fieldRefusal(t: Translate, e: unknown): { field: 'siteUrl' | 'locales' | 'source' | 'home' | 'timeZone'; text: string } | null {
  switch (errorCode(e)) {
    case 'invalid_site_url':
      return { field: 'siteUrl', text: t('Enter the address of a site, such as https://www.example.com.') }
    case 'invalid_locales':
      return { field: 'locales', text: languageCodesOnly(t) }
    case 'invalid_time_zone':
      return { field: 'timeZone', text: t('The server does not know this time zone. Choose another city.') }
    case 'source_not_found':
      return { field: 'source', text: t('That project is gone, or you can no longer open it. Choose another.') }
    case 'not_a_page':
      return { field: 'home', text: t('That page is gone or in the bin. Choose another.') }
  }
  return null
}

/** What is said of a copy whose source had media files the storage lacked. */
export const missingFilesNote = (t: Translate, n: number) =>
  n === 1
    ? t('1 media file was missing in the storage and is not in the copy.')
    : t('{n} media files were missing in the storage and are not in the copy.', { n })
