// What the ids in stored values are called (US-R168): pages, files and the
// choices of lists. Each is read once, the first time it is asked for, and is
// '' until it is here.
import { entryName, useLists, type ListEntry } from '~/composables/useLists'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { useTimeZone } from '~/composables/useTimeZone'
import { useTargets } from '~/composables/useTargets'
import { optionName } from '~/utils/choices'
import type { Names } from '~/utils/editor/valueWords'
import type { MediaAsset } from '~/utils/media'

/** The most entries read for one list, the API's own page limit. */
const MOST = 500

/** Values read one by one: `get` starts reading one it has not seen. */
function useReads<T>(read: (key: string) => Promise<T>) {
  const found = shallowReactive(new Map<string, T | Error>())
  const asked = new Set<string>()
  function get(key: string): T | Error | undefined {
    if (!asked.has(key)) {
      asked.add(key)
      read(key).then((v) => found.set(key, v), (e: unknown) => found.set(key, e instanceof Error ? e : new Error(String(e))))
    }
    return found.get(key)
  }
  return { found, get }
}

export function useNames() {
  const { t, locale, date, dateTime } = useT()
  const { getAsset } = useResonans()
  const lists = useLists()
  const { main } = useContentLanguages()
  const { zone } = useTimeZone()
  const targets = useTargets()
  const files = useReads(getAsset)
  const entries = useReads<ListEntry[]>((list) => lists.entries(list, { limit: MOST }).then((p) => p.entries))

  const loaded = computed(() => [...files.found.values()].filter((f): f is MediaAsset => !(f instanceof Error)))
  const picture = useAssetPictures(() => loaded.value)

  const gone = (e: Error, what: string) => ((e as { response?: { status: number } }).response?.status === 404 ? what : t('A name that could not be read'))

  function fileCalled(id: string, missing: string) {
    const f = files.get(id)
    return f instanceof Error ? gone(f, missing) : (f?.filename ?? '')
  }

  const names: Names = {
    page(id) {
      const page = targets.get(id)
      if (!page) return ''
      if (page === 'unread') return t('A name that could not be read')
      // A field that is gone from the model does not say what its id is of.
      if (page === 'gone') return fileCalled(id, t('Something that is no longer there'))
      return page.title || page.slug
    },
    file: (id) => fileCalled(id, t('A file that is no longer there')),
    choice(field, value) {
      if (!field.list) return optionName(field, value, locale.value, main.value)
      const all = entries.get(field.list)
      if (!all) return ''
      const entry = all instanceof Error ? undefined : all.find((e) => e.value === value)
      return entry ? entryName(entry, locale.value, main.value) : value
    },
    // A date without a time is that day everywhere. One with a time is on the
    // clock it was typed on.
    date: (iso, time) => (time ? dateTime(iso, zone.value) : date(`${iso}T00:00`)),
  }

  return {
    names,
    /** The picture of a file that is an image, once it is here. */
    picture(id: string) {
      const f = files.get(id)
      return f && !(f instanceof Error) ? picture(f) : undefined
    },
  }
}
