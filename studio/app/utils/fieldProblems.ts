// The broken rules of one field (US-R113), from the API's answer about the
// whole body.
import type { InjectionKey, Ref } from 'vue'
import type { Field } from '~/composables/useResonans'
import type { Problem } from '~/utils/components'
import { apiText } from '~/utils/errorText'
import { holdsComponents } from '~/utils/editor/componentTree'
import type { Translate } from '~/utils/shell'

/** A problem with its path as the form writes it: "body.2.heading.da". */
export type FieldProblem = Problem & { path: string }

export const FIELD_PROBLEMS: InjectionKey<Readonly<Ref<FieldProblem[]>>> = Symbol('field-problems')

/** What to say under the field on `path`. A translated field answers for the
 *  language on screen; a list of components for itself, not for what is in it.
 *  Alt text is asked for where the file is chosen (US-R119), and a link and a
 *  reference say themselves that what they point to is gone (US-R235). */
export function rulesBroken(t: Translate, problems: readonly FieldProblem[], field: Field, path: string, label: string, locale: string): string[] {
  const at = field.i18n ? `${path}.${locale}` : path
  const inside = (p: string) => !holdsComponents(field) && p.startsWith(`${at}.`)
  const saysGone = field.type === 'link' || field.type === 'reference'
  const says = (p: FieldProblem) => {
    // What to do about it; which value it is, the field shows itself (US-R231).
    if (p.rule === 'choice') return t('Pick another choice. The page cannot be published until then.')
    // The API names the field by its technical name.
    const named = p.field && p.message.startsWith(`${p.field} `) ? label + p.message.slice(p.field.length) : p.message
    return apiText(t, named) ?? t('Something in the form is not right. Check it and try again.')
  }
  const said = problems
    .filter((p) => p.rule !== 'alt' && !(saysGone && p.message.endsWith(' no longer exists')) && (p.path === at || inside(p.path)))
    .map(says)
  return [...new Set(said)]
}
