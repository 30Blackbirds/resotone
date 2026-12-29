// Finding a field by what its label says.
import type { Locator, Page } from '@playwright/test'

/** The field with exactly this label. */
export function field(scope: Page | Locator, label: string): Locator {
  return scope.getByLabel(label, { exact: true })
}
