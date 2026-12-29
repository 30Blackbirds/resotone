// A component while a developer changes it on the Components screen. Every
// change is made to the draft and sent in one save (US-R208), so what each
// button does is a plain function here and is tested without a browser.
import type { Confirmed, FieldInput } from '~/composables/useComponents'
import type { Field, FieldType } from '~/composables/useResonans'
import { cloneJson } from '~/utils/cloneJson'
import type { ComponentField, FieldTypeInfo, ModelComponent } from '~/utils/components'
import { TECHNICAL_NAME } from '~/utils/names'
import { BASE_GROUPS, canBeTitle, groupOf, titleField } from '~/utils/fieldLayout'
import { DEFAULT_FORMATS } from '~/utils/fieldOptions'

/** A field on screen. `key` stays the same through a rename and a move; `was`
 *  is its saved name, '' for one that is not saved yet. `showWhen` holds the
 *  other field's key here, so it follows a rename by itself. */
export interface DraftField extends ComponentField {
  key: string
  was: string
}

/** The active fields of a stored component as a draft. */
export function toDraft(c: Pick<ModelComponent, 'fields'>): DraftField[] {
  return c.fields.filter((f) => !f.removed).map((f) => ({ ...cloneJson(f), key: f.name, was: f.name }))
}

/** The draft on top of what a save stored. `sent` is the draft as it was sent:
 *  a field changed since then keeps the change, still to be saved, and every
 *  other one is as the API stored it. */
export function rebase(now: DraftField[], sent: DraftField[], saved: Pick<ModelComponent, 'fields'>): DraftField[] {
  const names = savedNames(sent)
  const before = new Map(sent.map((f) => [f.key, f]))
  const stored = new Map(toDraft(saved).map((f) => [f.key, f]))
  return now.map((f) => {
    const was = names.get(f.key)
    const same = was && JSON.stringify(f) === JSON.stringify(before.get(f.key)) && stored.get(was)
    if (same) return same
    const showWhen = f.showWhen && (names.get(f.showWhen) ?? f.showWhen)
    return { ...f, ...(was && { key: was, was }), ...(showWhen && { showWhen }) }
  })
}

/** What each field of a sent draft is called once saved, by its key: a saved
 *  field's key is its name. */
export const savedNames = (sent: DraftField[]): Map<string, string> => new Map(sent.map((f) => [f.key, f.name]))

/** What a component's fields say about other components. While this is the
 *  same, a change cannot move where any component is used. */
export const namedComponents = (c: Pick<ModelComponent, 'fields'>): string =>
  JSON.stringify(
    c.fields
      .filter((f) => !f.removed && (f.allow || f.component || f.refs || f.ref || f.of))
      .map((f) => [f.name, f.allow, f.component, f.refs, f.ref, f.of])
      .sort(([a], [b]) => String(a).localeCompare(String(b))),
  )

/** An empty setting is no setting: it is left out, as the API stores it. */
const isSet = (v: unknown): boolean => v !== undefined && v !== null && v !== '' && v !== false

/** The fields as the API takes them; a renamed field says what it was, and one
 *  with a confirmation what it lets go or fills in. */
export function toFields(draft: DraftField[], confirmed: Confirmed = {}): FieldInput[] {
  const names = new Map(draft.map((f) => [f.key, f.name]))
  return draft.map(({ key: _key, was, ...f }) => {
    const out: Record<string, unknown> = {}
    if (f.showWhen) f.showWhen = names.get(f.showWhen) ?? f.showWhen
    // `false` is a default a Yes or no field can have, so it is kept there.
    for (const [k, v] of Object.entries(f)) if (isSet(v) || (k === 'default' && v === false)) out[k] = v
    if (was && was !== f.name) out.renamedFrom = was
    if (was && confirmed.dropped?.[was]) out.confirmDropped = confirmed.dropped[was]
    if (confirmed.filled?.[f.name]) out.confirmFilled = confirmed.filled[f.name]
    if (was && confirmed.removed?.[was]) out.confirmRemoved = confirmed.removed[was]
    return out as unknown as FieldInput
  })
}

/** Names two fields share: a save would be refused, so it is said first. */
export function sharedNames(draft: DraftField[]): string[] {
  const names = draft.map((f) => f.name)
  return [...new Set(names.filter((n, i) => names.indexOf(n) !== i))]
}

/** Whether saving would change anything. */
export const isChanged = (c: Pick<ModelComponent, 'fields'>, draft: DraftField[]): boolean =>
  JSON.stringify(toFields(draft).map(sorted)) !== JSON.stringify(toFields(toDraft(c)).map(sorted))

const sorted = (o: object) => Object.fromEntries(Object.entries(o).sort(([a], [b]) => a.localeCompare(b)))

/** The names of the settings that differ from what is saved, for telemetry:
 *  names only, never what was typed. */
export function changedSettings(c: Pick<ModelComponent, 'fields'>, draft: DraftField[]): string[] {
  const names = new Set<string>()
  const before = new Map(toDraft(c).map((f) => [f.was, f]))
  for (const f of draft) {
    const b = before.get(f.was)
    if (!b) continue
    for (const k of new Set([...Object.keys(f), ...Object.keys(b)]) as Set<keyof DraftField>) {
      if (k === 'key' || k === 'was') continue
      if ((isSet(f[k]) || isSet(b[k])) && JSON.stringify(f[k]) !== JSON.stringify(b[k])) names.add(k)
    }
  }
  return [...names].sort()
}

/** A saved field that keeps its values in another way than before. */
export interface Reshaped {
  from: DraftField
  to: DraftField
}

/** The saved fields whose stored values change with the draft: another type,
 *  translated or not, one value or several, with a time or without. The API
 *  decides it the same way (internal/schema, Reshapes). */
export function reshapedFields(c: Pick<ModelComponent, 'fields'>, draft: DraftField[]): Reshaped[] {
  const before = new Map(toDraft(c).map((f) => [f.was, f]))
  return draft.flatMap((to) => {
    const from = before.get(to.was)
    if (!from) return []
    const same = from.type === to.type && (['i18n', 'multiple', 'includeTime'] as const).every((k) => !!from[k] === !!to[k])
    return same ? [] : [{ from, to }]
  })
}

/** Turning Translated on moves every value to the main language and nothing
 *  else, so there is nothing to ask. */
export const onlyTranslates = ({ from, to }: Reshaped): boolean =>
  from.type === to.type && !from.i18n && !!to.i18n && !!from.multiple === !!to.multiple && !!from.includeTime === !!to.includeTime

/** Whether the saved fields are in another order. */
export function isReordered(c: Pick<ModelComponent, 'fields'>, draft: DraftField[]): boolean {
  const kept = draft.filter((f) => f.was).map((f) => f.was)
  return toDraft(c).map((f) => f.was).filter((n) => kept.includes(n)).join() !== kept.join()
}

/** Why a field cannot be called this, or '' when it can. A removed field keeps
 *  its name, since it can be restored. */
export function fieldNameProblem(name: string, taken: string[]): '' | 'empty' | 'shape' | 'taken' {
  const n = name.trim()
  if (!n) return 'empty'
  if (!TECHNICAL_NAME.test(n)) return 'shape'
  return taken.includes(n) ? 'taken' : ''
}

let made = 0
const newKey = () => `new-${++made}`

/** The field changed as asked. Only one field is the title. */
export function changeField(draft: DraftField[], key: string, change: Partial<Field>): DraftField[] {
  return draft.map((f) => {
    if (f.key === key) return { ...f, ...change }
    return change.useAsTitle && f.useAsTitle ? { ...f, useAsTitle: undefined } : f
  })
}

/** A new field, last in the list. */
export function addField(draft: DraftField[], f: Field): DraftField[] {
  return [...draft, { ...f, key: newKey(), was: '' }]
}

/** A copy right after its original, with the same type, rules and display, but
 *  never the title: a component has one (US-R242). */
export function duplicateField(draft: DraftField[], key: string, name: string): DraftField[] {
  const i = draft.findIndex((f) => f.key === key)
  if (i < 0) return draft
  const copy: DraftField = { ...cloneJson(draft[i]!), name, key: newKey(), was: '', useAsTitle: undefined }
  return [...draft.slice(0, i + 1), copy, ...draft.slice(i + 1)]
}

export function dropField(draft: DraftField[], key: string): DraftField[] {
  return draft.filter((f) => f.key !== key)
}

/** The fields shown only when this one is filled in: it cannot be deleted
 *  before they are changed (US-R243). */
export const dependsOn = (draft: DraftField[], key: string): string[] =>
  draft.filter((f) => f.showWhen === key).map((f) => f.name)

/** The fields this one can wait for: every other one that does not already
 *  wait for it, directly or through others. */
export function conditionChoices(draft: DraftField[], key: string): DraftField[] {
  const self = draft.find((f) => f.key === key)
  const byKey = new Map(draft.map((f) => [f.key, f]))
  return draft.filter((f) => {
    let at: DraftField | undefined = f
    for (let step = 0; step <= draft.length && at; step++) {
      if (at === self) return false
      at = at.showWhen ? byKey.get(at.showWhen) : undefined
    }
    return true
  })
}

/** The groups to choose from: the three every component has, then its own. */
export const groupChoices = (draft: DraftField[]): string[] => [...new Set([...BASE_GROUPS, ...draft.map(groupOf)])]

/** How the title setting stands for a field: whether it is the title now, by
 *  choice or as the first that can be, and what turning it on replaces. */
export function titleState(draft: DraftField[], key: string): { can: boolean; on: boolean; byDefault: boolean; replaces: string } {
  const f = draft.find((x) => x.key === key)
  const now = titleField(draft)
  const on = !!f && now?.key === key
  return {
    can: !!f && canBeTitle(f.type),
    on,
    byDefault: on && !f?.useAsTitle,
    replaces: on ? '' : (now?.name ?? ''),
  }
}

// Settings every type has; the rest belong to one type and go when it changes.
const COMMON: (keyof DraftField)[] = ['key', 'was', 'name', 'label', 'help', 'required', 'group', 'width', 'showWhen']

/** The settings a new field of a type starts with. Which component a Component
 *  field takes is not one of them: that is for the developer to say. */
export function typeDefaults(type: FieldType, nestable: string[] = [], contentTypes: string[] = []): Partial<Field> {
  switch (type) {
    case 'blocks':
      return { allow: [...nestable] }
    case 'reference':
      return { refs: contentTypes.slice(0, 1) }
    case 'richtext':
      return { formatting: [...DEFAULT_FORMATS] }
    case 'asset':
      return { assetKinds: ['images'], requireAlt: true }
    case 'link':
      return { newTab: true }
    default:
      return {}
  }
}

/** The field with another type. The rules of the old type are dropped; what
 *  every type has is kept. */
export function withType(f: DraftField, info: FieldTypeInfo, defaults: Partial<Field> = {}): DraftField {
  const out = Object.fromEntries(COMMON.filter((k) => f[k] !== undefined).map((k) => [k, f[k]])) as unknown as DraftField
  out.type = info.type
  if (info.translatable && f.i18n) out.i18n = true
  if (canBeTitle(info.type) && f.useAsTitle) out.useAsTitle = true
  return { ...out, ...defaults }
}

/** The field with its saved type again: the rules it had come back with it. */
export const withSavedType = (f: DraftField, saved: DraftField): DraftField => ({
  ...Object.fromEntries(Object.entries(cloneJson(saved)).filter(([k]) => !COMMON.includes(k as keyof DraftField))),
  ...Object.fromEntries(COMMON.filter((k) => f[k] !== undefined).map((k) => [k, f[k]])),
}) as unknown as DraftField

/** The rules a type change drops, by setting name, for the dialog that asks. */
export const droppedSettings = (f: DraftField, next: DraftField): string[] =>
  (Object.keys(f) as (keyof DraftField)[]).filter((k) => isSet(f[k]) && !isSet(next[k]))
