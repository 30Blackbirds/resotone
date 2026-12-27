// Gives a field of the form the cursor, wherever the form is about to show it.

const CONTROL = 'input, textarea, select, [contenteditable="true"]'

/** Focuses what is typed or chosen in, inside an element; a list of components
 *  has only its buttons. */
export function focusControl(el: HTMLElement | null | undefined) {
  ;(el?.querySelector<HTMLElement>(CONTROL) ?? el?.querySelector<HTMLElement>('button'))?.focus({ preventScroll: true })
}

/** Waits for the field on a body path to be drawn inside `root`, since a tab
 *  takes the length of its transition to show its fields, and focuses it. A
 *  field that is not shown (US-R241) gives nothing. */
export async function focusField(root: () => HTMLElement | null | undefined, path: string) {
  const find = () => root()?.querySelector<HTMLElement>(`[data-field-path="${path}"]`)
  for (let i = 0; i < 40 && !find(); i++) await new Promise((done) => setTimeout(done, 25))
  find()?.scrollIntoView({ block: 'center', behavior: 'smooth' })
  focusControl(find())
}
