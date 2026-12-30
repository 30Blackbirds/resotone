// The choices of an Option field: those typed on the field, or the entries of
// the list it names, read again when the field names another list. A list with
// more entries than one answer holds is searched instead (US-R254).
import type { Field } from './useResonans'
import type { Choice } from '~/utils/fieldOptions'
import type { MaybeRefOrGetter } from 'vue'
import { optionName } from '~/utils/choices'
import { useContentLanguages } from './useContentLanguages'
import { entryName, useLists, type ListEntry } from './useLists'

/** The most entries read for one field, the API's own page limit. */
const MOST = 500

type Source = Pick<Field, 'list' | 'options' | 'optionNames'>

export function useChoices(
  field: () => Source,
  locale: MaybeRefOrGetter<string>,
  /** The values that are chosen: their names are found also when the list is
   *  longer than what is read of it. */
  picked: () => string[] = () => [],
) {
  const entries = shallowRef<ListEntry[]>([])
  /** How many entries the list has; null until it is read. */
  const total = ref<number | null>(null)
  /** The chosen values that were looked up one by one; null for one that the
   *  list does not have. */
  const looked = shallowRef(new Map<string, ListEntry | null>())
  const api = useLists()
  const { main } = useContentLanguages()
  watch(
    () => field().list,
    async (list) => {
      entries.value = []
      total.value = null
      looked.value = new Map()
      if (!list) return
      const page = await api.entries(list, { limit: MOST }).catch(() => null)
      if (!page || field().list !== list) return
      entries.value = page.entries
      total.value = page.total
    },
    { immediate: true },
  )
  /** The list has more entries than were read. */
  const many = computed(() => (total.value ?? 0) > entries.value.length)
  const label = (e: ListEntry) => entryName(e, toValue(locale), main.value)
  const asChoice = (e: ListEntry): Choice => ({ value: e.value, label: label(e) })

  watch([many, picked], async () => {
    const { list } = field()
    if (!list || !many.value) return
    for (const value of picked()) {
      if (looked.value.has(value) || entries.value.some((e) => e.value === value)) continue
      const page = await api.entries(list, { search: value, limit: MOST }).catch(() => null)
      if (field().list !== list) return
      const entry = page?.entries.find((e) => e.value === value)
      // Only a whole answer says that the list does not have it.
      if (page && (entry || page.total <= page.entries.length)) looked.value = new Map(looked.value).set(value, entry ?? null)
    }
  }, { immediate: true })

  const choices = computed<Choice[]>(() => {
    const f = field()
    if (f.list) return entries.value.map(asChoice)
    return (f.options ?? []).map((value) => ({ value, label: optionName(f, value, toValue(locale), main.value) }))
  })
  const has = (value: string) => choices.value.some((c) => c.value === value)
  return {
    choices,
    many,
    /** The value is certainly not one of the choices. */
    isGone: (value: string) => {
      if (has(value)) return false
      if (!field().list) return true
      return total.value !== null && (!many.value || looked.value.get(value) === null)
    },
    /** What a chosen value is called. */
    nameOf: (value: string) => {
      const entry = looked.value.get(value)
      return choices.value.find((c) => c.value === value)?.label ?? (entry ? label(entry) : value)
    },
    /** The first entries of the list whose value or name holds the text. */
    find: async (search: string, limit: number) => {
      const page = await api.entries(field().list ?? '', { search, limit })
      return { choices: page.entries.map(asChoice), total: page.total }
    },
  }
}
