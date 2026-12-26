// The choices of an Option field: those typed on the field, or the entries of
// the list it names, read again when the field names another list.
import type { Field } from './useResonans'
import type { Choice } from '~/utils/fieldOptions'
import type { MaybeRefOrGetter } from 'vue'
import { entryName, useLists, type ListEntry } from './useLists'

/** The most entries read for one field, the API's own page limit. */
const MOST = 500

export function useChoices(field: () => Pick<Field, 'list' | 'options'>, locale: MaybeRefOrGetter<string>) {
  const entries = ref<ListEntry[]>([])
  const api = useLists()
  watch(
    () => field().list,
    async (list) => {
      entries.value = []
      if (!list) return
      const page = await api.entries(list, { limit: MOST }).catch(() => null)
      if (page && field().list === list) entries.value = page.entries
    },
    { immediate: true },
  )
  return computed<Choice[]>(() => (field().list ? entries.value.map((e) => ({ value: e.value, label: entryName(e, toValue(locale)) })) : (field().options ?? []).map((o) => ({ value: o, label: o }))))
}
