// The project picker's choices. Kept out of the component so the rules can be
// tested without a browser.
import type { SelectOption, SelectOptionGroup } from '@grundtone/vue'
import type { Me } from '~/composables/useResonans'

/** A project the signed-in person can open. */
export interface ProjectChoice {
  id: string
  name: string
}

/** Every project in `me`, in the order the server sent them. */
export function projectChoices(me: Me | null | undefined): ProjectChoice[] {
  return (me?.orgs ?? []).flatMap((o) => o.projects.map((p) => ({ id: p.id, name: p.name })))
}

/** The picker's options: the token's own project first, under `defaultLabel`
 *  with the value "", then one group per organisation that has projects. */
export function projectOptions(
  me: Me | null | undefined,
  defaultLabel: string,
): (SelectOption | SelectOptionGroup)[] {
  const groups = (me?.orgs ?? [])
    .filter((o) => o.projects.length > 0)
    .map((o) => ({ label: o.name, options: o.projects.map((p) => ({ value: p.id, label: p.name })) }))
  return [{ value: '', label: defaultLabel }, ...groups]
}

/** The project to remember for a picked value; null for the token's own. */
export function pickedProject(me: Me | null | undefined, value: string): ProjectChoice | null {
  return projectChoices(me).find((p) => p.id === value) ?? null
}
