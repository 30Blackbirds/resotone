// The one selection of an editor and what is done to the component it is on
// (US-R112 to US-R117). The page, Layers, the panel and the lists of
// components all read and set this selection; none keeps its own. It is the
// component's key and the field in it, so it stays on a component that moves.
import type { InjectionKey } from 'vue'
import type { useDraftEditor } from '~/composables/useDraftEditor'
import {
  allowedIn, componentLine, componentsIn, copyComponent, countInside, fieldsOf, holdsComponents, insertAt, movePlace, newComponent, pathTo, placeAt, placesOf,
  removePlace, setAt, valueAt, whyNotAdd, whyNotRemove, withText, type Component, type Limit, type Model, type Place, type Slot,
} from '~/utils/editor/componentTree'
import type { FieldRef } from '~/utils/editor/fieldRef'
import { track } from '~/utils/telemetry'

interface Options {
  model: () => Model
  canEdit: () => boolean
  /** The language components are named in. */
  locale: () => string
}

export function useComponentEditor(ed: Pick<ReturnType<typeof useDraftEditor>, 'current' | 'setBody' | 'undo'>, { model, canEdit, locale }: Options) {
  const { t } = useT()
  const body = computed(() => ed.current.value.body)
  const places = computed(() => placesOf(body.value, model()))

  // --- the selection ---
  const selection = ref({ key: '', field: '' })
  /** The selected component; none is the document itself, also when an undo took
   *  the component away. */
  const selected = computed(() => places.value.find((p) => p.key && p.key === selection.value.key))
  const selectedKey = computed(() => selected.value?.key ?? '')
  /** The body path of the selected field, else of the component; null is the document. */
  const selectedPath = computed(() => {
    const at = selected.value
    if (selection.value.key && !at) return null
    return [at?.path, selection.value.field].filter(Boolean).join('.') || null
  })
  const trail = computed(() => pathTo(selected.value))

  /** Selects a component by its key; '' is the document. A key no component
   *  has is ignored (US-R112). */
  function select(key: string) {
    const place = places.value.find((p) => p.key === key)
    if (key && !place) return
    if (place && key !== selectedKey.value) track('editor.component_selected', { component: place.component._type })
    selection.value = { key, field: '' }
  }

  /** Selects the innermost component on a body path, and the field in it. A
   *  path into a component that is not there yet is the empty place for it. */
  function selectPath(path: string) {
    const place = placeAt(places.value, path)
    select(place?.key ?? '')
    const field = place ? path.slice(place.path.length + 1) : path
    const { fields, components } = model()
    const own = (place ? fieldsOf(place.component._type, components) : fields).find((f) => field.startsWith(`${f.name}.`))
    selection.value = { key: place?.key ?? '', field: own && holdsComponents(own) ? own.name : field }
  }

  /** The field that has the cursor is the selected one. A field of another
   *  component is not: it is on its way out of the panel. */
  function pickField(path: string) {
    const at = selected.value
    if (placeAt(places.value, path)?.key === at?.key) selection.value = { key: selection.value.key, field: at ? path.slice(at.path.length + 1) : path }
  }

  // --- what a change says ---
  // Both are about the document as it is now. The next change to anything in it
  // takes them away, since the Undo beside "Deleted" would then undo that.
  interface Said {
    blocked?: Limit & { key: string }
    deleted?: { key: string; name: string; inside: number }
  }
  const said = shallowRef<Said & { at: unknown }>()
  const now = computed(() => (said.value?.at === toRaw(ed.current.value) ? said.value : undefined))
  const say = (what: Said) => (said.value = { ...what, at: toRaw(ed.current.value) })

  const limitText = ({ rule, n }: Limit) => {
    if (rule === 'most') return n === 1 ? t('At most 1 component') : t('At most {n} components', { n })
    return n === 1 ? t('At least 1 component is needed') : t('At least {n} components are needed', { n })
  }
  const blocked = computed(() => {
    const b = now.value?.blocked
    return b && b.key === selectedKey.value ? limitText(b) : ''
  })
  const deleted = computed(() => {
    const d = now.value?.deleted
    if (!d) return ''
    if (!d.inside) return t('Deleted {name}', { name: d.name })
    return d.inside === 1 ? t('Deleted {name} and 1 component inside it', { name: d.name }) : t('Deleted {name} and {n} components inside it', { name: d.name, n: d.inside })
  })

  // --- changes ---
  const holds = (slot: Slot) => componentsIn(slot.field, valueAt(body.value, slot.path))

  /** What a field offers to add, and why it offers nothing. */
  function offer(slot: Slot): { names: string[]; why: string } {
    const names = allowedIn(slot.field, model().components)
    if (!names.length) return { names, why: t('No components are allowed here') }
    const limit = whyNotAdd(slot.field, holds(slot).length)
    return limit ? { names: [], why: limitText(limit) } : { names, why: '' }
  }

  /** Adds a component to a field and selects it: right after the selected one
   *  when that is in the same list, else at the end. */
  function add(slot: Slot, type: string) {
    if (!canEdit() || !offer(slot).names.includes(type)) return
    const component = newComponent(type, model().components)
    // Selected in the list itself, or somewhere inside one of its components.
    const after = trail.value.find((p) => p.slot.path === slot.path)
    ed.setBody(insertAt(body.value, slot, after ? after.index + 1 : holds(slot).length, component))
    track('editor.component_added', { component: type })
    selection.value = { key: component._key as string, field: '' }
  }

  function change(name: 'moved' | 'duplicated' | 'deleted', place: Place | undefined, limit: Limit | null | undefined, make: (p: Place) => void) {
    if (!place || !canEdit()) return
    if (limit) return void say({ blocked: { ...limit, key: place.key } })
    make(place)
    track(`editor.component_${name}`, { component: place.component._type })
  }

  function move(by: -1 | 1) {
    const at = selected.value
    if (at?.index === (by < 0 ? 0 : at && at.siblings - 1)) return
    change('moved', at, null, (p) => ed.setBody(movePlace(body.value, p, by)))
  }

  function duplicate() {
    const at = selected.value
    change('duplicated', at, at && whyNotAdd(at.slot.field, at.siblings), (p) => {
      const copy = copyComponent(p.component)
      ed.setBody(insertAt(body.value, p.slot, p.index + 1, copy))
      selection.value = { key: copy._key as string, field: '' }
    })
  }

  /** Deletes the selected component with what is inside it, and selects the
   *  one it was in. */
  function remove() {
    const at = selected.value
    change('deleted', at, at && whyNotRemove(at.slot.field, at.siblings), (p) => {
      const inside = countInside(places.value, p)
      ed.setBody(removePlace(body.value, p))
      selection.value = { key: p.parent?.key ?? '', field: '' }
      say({ deleted: { key: p.key, name: p.component._type, inside } })
    })
  }

  /** Takes the deletion back and selects the component again. */
  function undoDelete() {
    const key = now.value?.deleted?.key
    if (!key) return
    ed.undo()
    selection.value = { key, field: '' }
  }

  function fieldAt(path: string) {
    const place = placeAt(places.value, path)
    const { fields, components } = model()
    const [name = '', ...inside] = (place ? path.slice(place.path.length + 1) : path).split('.')
    return { key: place?.key ?? '', name, inside: inside.length > 0, field: (place ? fieldsOf(place.component._type, components) : fields).find((f) => f.name === name) }
  }

  /** The field on a body path, as the undo history knows it. */
  function fieldRef(path: string): FieldRef {
    const { key, name, field } = fieldAt(path)
    return { key, name, ...(field?.i18n ? { locale: locale() } : {}) }
  }

  /** Sets a field of the selected component, or of the document. */
  function setField(name: string, value: unknown) {
    if (!canEdit()) return
    const at = selected.value
    const path = at ? `${at.path}.${name}` : name
    ed.setBody(setAt(body.value, path, value), fieldRef(path))
  }

  let typedAt = ''
  /** Sets a text typed on the page itself, on its body path (US-R371). The site
   *  says what can be typed in, so only a plain text field takes it: a rich text
   *  has formatting, and a choice or a link has rules of its own. */
  function setTextAt(path: string, typed: string) {
    const { field, inside } = fieldAt(path)
    if (!canEdit() || inside || (field?.type !== 'string' && field?.type !== 'text')) return
    // As in the panel, where the box for one line takes no line break.
    const value = field.type === 'string' ? typed.replace(/\s*[\r\n]\s*/g, ' ') : typed
    ed.setBody(setAt(body.value, path, withText(valueAt(body.value, path), value, field.i18n ? locale() : undefined)), fieldRef(path))
    if (typedAt !== path) track('bridge.text_edited', { type: field.type })
    typedAt = path
  }

  return {
    body, places, selected, selectedKey, selectedPath, trail, blocked, deleted, canEdit: computed(canEdit),
    components: computed(() => model().components),
    /** How a component is named in lists: "card · Concerts". */
    line: (c: Component) => componentLine(c, model().components, locale()),
    selection: readonly(selection),
    select, selectPath, pickField, offer, add, move, duplicate, remove, undoDelete, setField, setTextAt, fieldRef,
  }
}

export type ComponentEditor = ReturnType<typeof useComponentEditor>

/** The component editor around a form, for the lists of components in it. */
export const COMPONENT_EDITOR: InjectionKey<ComponentEditor> = Symbol('component-editor')
