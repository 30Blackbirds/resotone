/** A name in three parts: before what was searched for, that, and after it. */
export function highlight(name: string, text: string): { before: string; hit?: string; after?: string } {
  const at = text ? name.toLowerCase().indexOf(text.toLowerCase()) : -1
  return at < 0 ? { before: name } : { before: name.slice(0, at), hit: name.slice(at, at + text.length), after: name.slice(at + text.length) }
}
