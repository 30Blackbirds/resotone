// The project picker's choices. Kept out of the component so the rules can be
// tested without a browser.
import type { Me } from '~/composables/useResonans'

/** One choice in the picker: a <option>. */
export interface SelectOption {
  value: string
  label: string
}

/** An organisation's projects: an <optgroup>. */
export interface SelectOptionGroup {
  label: string
  options: SelectOption[]
}

/** Tells a group from a single option. */
export function isGroup(o: SelectOption | SelectOptionGroup): o is SelectOptionGroup {
  return 'options' in o
}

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

/** The signed-in person's role in a project; undefined when `me` does not list it. */
export function projectRole(me: Me | null | undefined, id: string): string | undefined {
  for (const o of me?.orgs ?? []) {
    const p = o.projects.find((x) => x.id === id)
    if (p) return p.role
  }
  return undefined
}

const ROLES = ['viewer', 'editor', 'publisher', 'developer', 'admin']

/** Whether `role` is at least `min` (the server's order, internal/auth). No role is below viewer. */
export function roleAtLeast(role: string | undefined, min: string): boolean {
  const have = ROLES.indexOf(role ?? '')
  return have >= 0 && have >= ROLES.indexOf(min)
}
