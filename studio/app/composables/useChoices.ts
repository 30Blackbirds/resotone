// The choices of an Option field: those typed on the field, or the entries of
// the list it names, read again when the field names another list.
import type { Field } from './useResonans'
import type { Choice } from '~/utils/fieldOptions'
import type { MaybeRefOrGetter } from 'vue'
import { optionName } from '~/utils/choices'
import { useContentLanguages } from './useContentLanguages'
import { entryName, useLists, type ListEntry } from './useLists'

/** The most entries read for one field, the API's own page limit. */
const MOST = 500

export function useChoices(field: () => Pick<Field, 'list' | 'options' | 'optionNames'>, locale: MaybeRefOrGetter<string>) {
  const entries = ref<ListEntry[]>([])
  /** Every entry of the list is here. */
  const whole = ref(false)
  const api = useLists()
  const { main } = useContentLanguages()
  watch(
    () => field().list,
    async (list) => {
      entries.value = []
      whole.value = false
      if (!list) return
      const page = await api.entries(list, { limit: MOST }).catch(() => null)
      if (!page || field().list !== list) return
      entries.value = page.entries
      whole.value = page.total <= page.entries.length
    },
    { immediate: true },
  )
  const choices = computed<Choice[]>(() => {
    const f = field()
    if (f.list) return entries.value.map((e) => ({ value: e.value, label: entryName(e, toValue(locale), main.value) }))
    return (f.options ?? []).map((value) => ({ value, label: optionName(f, value, toValue(locale), main.value) }))
  })
  return {
    choices,
    /** The value is certainly not one of the choices. */
    isGone: (value: string) => (!field().list || whole.value) && !choices.value.some((c) => c.value === value),
  }
}
