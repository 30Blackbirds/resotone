// What someone has typed and not saved, on top of a saved version that changed
// under it: only what changed there is taken over.
import { stable, type Editable } from './dirty'

type Values = Record<string, unknown>
const isValues = (v: unknown): v is Values => !!v && typeof v === 'object' && !Array.isArray(v)
const same = (a: unknown, b: unknown) => stable(a) === stable(b)

function values(before: unknown, after: unknown, mine: unknown): unknown {
  if (same(before, after)) return mine
  if (!isValues(after) || !isValues(mine)) return after
  // Field by field, so a new title in one language leaves the others.
  const was = isValues(before) ? before : {}
  const out = { ...mine }
  for (const k of new Set([...Object.keys(was), ...Object.keys(after)])) {
    if (same(was[k], after[k])) continue
    if (k in after) out[k] = values(was[k], after[k], mine[k])
    else delete out[k]
  }
  return out
}

/** `mine` with what changed from `before` to `after`. */
export const carryOver = (before: Editable, after: Editable, mine: Editable): Editable => ({
  title: values(before.title, after.title, mine.title) as string,
  slug: values(before.slug, after.slug, mine.slug) as string,
  body: values(before.body ?? {}, after.body ?? {}, mine.body) as Editable['body'],
})
