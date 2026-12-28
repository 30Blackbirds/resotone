// Finding a field by what its label says.
import type { Locator, Page } from '@playwright/test'

/** The field with exactly this label. A required one has a star after it, which
 *  is for the eye alone: the field itself says that it is required. */
export function field(scope: Page | Locator, label: string): Locator {
  return scope.getByLabel(new RegExp(`^${label.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}\\s*(\\*\\s*)?$`))
}
