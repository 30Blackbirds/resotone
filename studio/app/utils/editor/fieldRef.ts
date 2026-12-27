// Which field of a document a change was to. A component is known by its key,
// so the field is found again after the component moved.
import type { Editable } from './dirty'
import type { UndoField } from './undo'

export type FieldRef =
  | { meta: 'title' | 'slug' }
  /** `key` '' is the document itself; `locale` is set for a translated field. */
  | { key: string; name: string; locale?: string }

type Values = Record<string, unknown>
const isObject = (v: unknown): v is Values => !!v && typeof v === 'object' && !Array.isArray(v)

function componentOf(v: unknown, key: string): Values | undefined {
  if (isObject(v) && v._key === key) return v
  for (const inner of Array.isArray(v) ? v : isObject(v) ? Object.values(v) : []) {
    const found = componentOf(inner, key)
    if (found) return found
  }
}

function put(to: Values, name: string, v: unknown) {
  if (v === undefined) delete to[name]
  else to[name] = v
}

/** The field as the undo history needs it. */
export function undoField(ref: FieldRef): UndoField<Editable> {
  return {
    id: JSON.stringify(ref),
    copy(from, to) {
      if ('meta' in ref) return void (to[ref.meta] = from[ref.meta])
      const [a, b] = [from, to].map((s) => (ref.key ? componentOf(s.body, ref.key) : s.body))
      if (!a || !b) return // not on the page then
      if (!ref.locale) return put(b, ref.name, a[ref.name])
      const texts: Values = isObject(b[ref.name]) ? { ...(b[ref.name] as Values) } : {}
      put(texts, ref.locale, isObject(a[ref.name]) ? (a[ref.name] as Values)[ref.locale] : undefined)
      put(b, ref.name, Object.keys(texts).length ? texts : undefined)
    },
  }
}
