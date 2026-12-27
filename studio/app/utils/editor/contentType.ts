// The icon of a content type. The project names its types itself, so it is a
// guess from the name.
import type { StudioIcon } from '~/utils/icons'

const ICONS: [RegExp, StudioIcon][] = [
  [/release|album|track|song|record/, 'music'],
  [/event|concert|tour|show/, 'calendar'],
  [/post|article|news|story/, 'file-text'],
  [/person|artist|author|member/, 'user'],
  [/course|book|guide/, 'book-open'],
]

/** A plain page for a name that says nothing. */
export function typeIcon(type: string): StudioIcon {
  const name = type.toLowerCase()
  return ICONS.find(([re]) => re.test(name))?.[1] ?? 'file'
}
