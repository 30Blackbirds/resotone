/**
 * The attributes that tell Studio what an element shows. Spread them on the
 * element, in a preview only. This works on the server too.
 */
export function attrs(of: {
  /** The component's `_key`. */
  key?: string | undefined
  /** The component's `_type`. */
  component?: string | undefined
  /** Where the value is in the page, such as `data.title` or `components.2.heading`. */
  path?: string | undefined
  /** True when the element shows a plain text and nothing else, so it can be typed in. */
  text?: boolean | undefined
}): Record<string, string> {
  return {
    ...(of.key && { 'data-resotone-key': of.key }),
    ...(of.component && { 'data-resotone-component': of.component }),
    ...(of.path && { 'data-resotone-path': of.path }),
    ...(of.text && { 'data-resotone-text': '' }),
  }
}
