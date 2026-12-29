// What links and references point to (US-R234, US-R236): where the ids are in
// a document, and what is said of the document behind one.
import type { Field } from '~/composables/useResonans'
import { fieldsOf, placesOf, type Body, type Model } from '~/utils/editor/componentTree'
import type { EditorStatus, TreeItem } from '~/utils/editor/types'
import { isObject } from '~/utils/isObject'
import { tabLabel } from '~/utils/names'
import type { Translate } from '~/utils/shell'

/** The document behind an id; 'gone' when it is in the bin or deleted, and
 *  'unread' when that could not be asked. */
export type Target = TreeItem | 'gone' | 'unread'

/** The types a reference takes: several, or the older single one. */
export const refsOf = (f: Field): string[] => (f.refs?.length ? f.refs : f.ref ? [f.ref] : [])

const pageOf = (link: unknown) => (isObject(link) && link.kind === 'page' ? link.target : undefined)
const linksIn = (text: unknown) => (Array.isArray(text) ? text.filter(isObject).flatMap((block) => (Array.isArray(block.markDefs) ? block.markDefs : [])) : [])

function idsIn(field: Field, value: unknown): unknown[] {
  if (field.type === 'link') return [pageOf(value)]
  if (field.type === 'reference') return Array.isArray(value) ? value : [value]
  if (field.type === 'richtext') return (field.i18n && isObject(value) ? Object.values(value) : [value]).flatMap(linksIn).map(pageOf)
  return []
}

/** The id of every document a document points to, each once: those in its own
 *  fields, in its components and in links in its texts. */
export function targetIds(body: Body, model: Model): string[] {
  const forms = [
    { fields: model.fields, values: body },
    ...placesOf(body, model).map((p) => ({ fields: fieldsOf(p.component._type, model.components), values: p.component as Body })),
  ]
  const ids = forms.flatMap(({ fields, values }) => fields.flatMap((f) => idsIn(f, values[f.name])))
  return [...new Set(ids.filter((id): id is string => typeof id === 'string' && !!id))]
}

/** The line under a title: "/campaign/nordlys-live · Page". */
export const placeOf = (item: TreeItem): string => [item.slug && `/${item.slug}`, tabLabel(item.type)].filter(Boolean).join(' · ')

/** What a row shows of a target. */
export interface TargetWords {
  title: string
  sub?: string
  status?: EditorStatus
  /** Why the document cannot be published with this target. */
  error?: string
  /** What the site does with it until something else happens. */
  note?: string
}

/** The words for a target; undefined is one that is still being read. `refs`
 *  are the types a reference takes; a link has none. */
export function targetWords(t: Translate, target: Target | undefined, refs?: string[]): TargetWords {
  if (!target) return { title: t('One moment…') }
  if (target === 'unread') return { title: t('A name that could not be read') }
  if (target === 'gone') {
    const sub = t('It is in the bin or gone')
    if (!refs) return { title: t('Deleted page'), sub, error: t('Choose another page, or remove the link. The page cannot be published until then.') }
    return {
      title: refs.length === 1 ? t('Deleted: {type}', { type: tabLabel(refs[0]!) }) : t('Deleted document'),
      sub,
      error: t('Choose another, or remove this one. The page cannot be published until then.'),
    }
  }
  const draft = target.status === 'draft'
  return {
    title: target.title || target.slug,
    sub: placeOf(target),
    status: target.status,
    note: !draft ? undefined : refs ? t('Not published yet. The site leaves it out until it is.') : t('Not published yet. The site leaves this link out until it is.'),
  }
}
