/** The rows of a list of ids, each with a key: one that is there again has a
 *  number too. */
export function rowsOf<T>(values: T[], idOf: (value: T) => string) {
  const seen = new Map<string, number>()
  return values.map((value) => {
    const id = idOf(value)
    const n = seen.get(id) ?? 0
    seen.set(id, n + 1)
    return { key: `${id}:${n}`, id, value }
  })
}
