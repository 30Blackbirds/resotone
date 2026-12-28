// Whether the editor holds changes that are not saved (US-R130: Save is
// disabled when nothing changed; leaving warns when something did).

export interface Editable {
  title: string
  /** The last part of the address: the rest is the folder's. */
  slug: string
  body: Record<string, unknown>
}

/** Key order does not count as a change. */
export function stable(v: unknown): string {
  return JSON.stringify(v, (_k, val) =>
    val && typeof val === 'object' && !Array.isArray(val)
      ? Object.fromEntries(Object.entries(val as Record<string, unknown>).sort(([a], [b]) => a.localeCompare(b)))
      : val,
  )
}

export function isDirty(saved: Editable | null, current: Editable): boolean {
  if (!saved) return false
  return stable(saved) !== stable(current)
}

/** Only what changed, for the PUT /draft body. */
export function draftPatch(saved: Editable, current: Editable): Partial<Editable> {
  const out: Partial<Editable> = {}
  if (saved.title !== current.title) out.title = current.title
  if (saved.slug !== current.slug) out.slug = current.slug
  if (stable(saved.body) !== stable(current.body)) out.body = current.body
  return out
}
