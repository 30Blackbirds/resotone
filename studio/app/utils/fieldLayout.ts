// How a component's fields sit in the editor (US-R238 to US-R241): the groups
// that become tabs, the fields shown only when another is filled in, and the
// field that names a component in lists. The API applies the same rules when
// it publishes (internal/schema/layout.go).
import type { InjectionKey, Ref } from 'vue'
import type { Field, FieldType } from '~/composables/useResonans'
import { hasText } from '~/utils/richText/portableText'
import type { Translate } from '~/utils/shell'

/** The group of a field that names none. */
export const CONTENT_GROUP = 'Content'
const SETTINGS_GROUP = 'Settings'
/** The groups every component can use; any other name is a group of its own. */
export const BASE_GROUPS = [CONTENT_GROUP, 'SEO', SETTINGS_GROUP]

/** What a group is called on screen: the two Resotone names itself are in the
 *  interface language, a group somebody named keeps its name. */
export function groupLabel(t: Translate, name: string): string {
  if (name === CONTENT_GROUP) return t('Content')
  return name === SETTINGS_GROUP ? t('Settings') : name
}

export const groupOf = (f: Pick<Field, 'group'>): string => f.group?.trim() || CONTENT_GROUP

export interface FieldGroup {
  name: string
  fields: Field[]
}

/** The groups in use, in the order of the first field that uses each. A group
 *  no field uses is not there. */
export function groupFields(fields: Field[]): FieldGroup[] {
  const groups: FieldGroup[] = []
  for (const f of fields) {
    const name = groupOf(f)
    const g = groups.find((x) => x.name === name)
    if (g) g.fields.push(f)
    else groups.push({ name, fields: [f] })
  }
  return groups
}

/** Whether a stored value counts as filled in. A Yes or no field is filled in
 *  once it is answered, "No" too. A translated one is read in the project's
 *  default language when that is known, as the API does. */
export function filledIn(f: Field, v: unknown, locale = ''): boolean {
  if (v === undefined || v === null) return false
  if (typeof v === 'string') return v.trim() !== ''
  if (Array.isArray(v)) return f.type === 'richtext' ? hasText(v) : v.length > 0
  if (typeof v === 'object') {
    const o = v as Record<string, unknown>
    if (f.type === 'link') return filledIn({ ...f, type: 'string' }, o.target)
    if (f.type === 'asset') return filledIn({ ...f, type: 'string' }, o.asset)
    if (f.i18n && locale) return filledIn({ ...f, i18n: false }, o[locale])
    if (f.i18n) return Object.values(o).some((x) => filledIn({ ...f, i18n: false }, x))
  }
  return true
}

/** The fields shown for these values: a hidden field hides those that wait for
 *  it too. A condition on a field that is gone is no condition. */
export function visibleFields(fields: Field[], values: Record<string, unknown>, locale = ''): Field[] {
  const byName = new Map(fields.map((f) => [f.name, f]))
  return fields.filter((f) => {
    let at: Field | undefined = f
    for (let step = 0; step < fields.length && at?.showWhen; step++) {
      const on = byName.get(at.showWhen)
      if (!on) return true
      if (!filledIn(on, values[on.name], locale)) return false
      at = on
    }
    return true
  })
}

const TITLE_TYPES: FieldType[] = ['string', 'text', 'number', 'date', 'enum']

/** Whether a field of this type can be the title: its value reads as text. */
export const canBeTitle = (type: FieldType): boolean => TITLE_TYPES.includes(type)

/** The field a developer chose as the title, if any. */
export const markedTitle = <F extends Field>(fields: F[]): F | undefined => fields.find((f) => f.useAsTitle)

/** The field that names a component: the chosen one, else its first field when
 *  that can. With neither, the component's own name is used. */
export const titleField = <F extends Field>(fields: F[]): F | undefined =>
  markedTitle(fields) ?? fields.slice(0, 1).find((f) => canBeTitle(f.type))

/** A value of a title field as one line; '' when it is not filled in. A
 *  translated value is read in `locale`, else in the first language it has. */
export function titleText(f: Field | undefined, v: unknown, locale = ''): string {
  if (!f || v === undefined || v === null) return ''
  if (Array.isArray(v)) return v.map((x) => titleText(f, x)).filter(Boolean).join(', ')
  if (typeof v === 'object') {
    const o = v as Record<string, unknown>
    const own = titleText(f, o[locale])
    return own || (Object.values(o).map((x) => titleText(f, x)).find(Boolean) ?? '')
  }
  return String(v).replace(/\s+/g, ' ').trim()
}

/** What a document is called in lists: its chosen title field, else its own
 *  title. The page tree gets the same from the API. */
export function documentTitle(
  d: { title: string; body?: Record<string, unknown> },
  fields: Field[] = [],
  locale = '',
): string {
  const f = markedTitle(fields)
  return titleText(f, f && d.body?.[f.name], locale) || d.title
}

/** The path of the field selected in the editor ("body.2.heading"). A form
 *  opens the tab that holds it. */
export const SELECTED_PATH: InjectionKey<Readonly<Ref<string | null>>> = Symbol('selected-path')
