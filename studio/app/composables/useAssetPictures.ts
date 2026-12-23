import type { MediaAsset } from '~/utils/media'

// The API makes two pictures at a time and lets a few requests wait, so a bin
// of new files asks for a few at once, in turn, for every part of the page.
const AT_ONCE = 4
const TRIES = 4
let busy = 0
const waiting: (() => void)[] = []

async function inTurn<T>(fn: () => Promise<T>): Promise<T> {
  if (busy >= AT_ONCE) await new Promise<void>((go) => waiting.push(go))
  else busy++
  try {
    return await fn()
  } finally {
    // The turn goes straight to the next one waiting.
    const next = waiting.shift()
    if (next) next()
    else busy--
  }
}

/** Seconds to wait before asking again, or null when that cannot help. */
function retryAfter(e: unknown): number | null {
  const res = (e as { response?: { status: number; headers: Headers } })?.response
  if (res?.status !== 503) return null
  const seconds = Number(res.headers.get('retry-after'))
  return seconds > 0 && seconds <= 60 ? seconds : 5
}

/**
 * The picture to draw for each image among `assets`. A live file has a public
 * address. A file in the bin has none (US-R289), so its picture is fetched
 * from the API as the person signed in. It is undefined until it is here, and
 * when it cannot be had.
 */
export function useAssetPictures(assets: () => MediaAsset[]) {
  const api = useResonans()
  const publicUrl = (a: MediaAsset) => a.previewUrl || a.url
  // By the file and its public address: replaced content has a new one.
  const keyOf = (a: MediaAsset) => `${a.id} ${a.url}`
  const fetched = ref(new Map<string, string>())
  const wanted = new Map<string, AbortController>()

  function drop(key: string) {
    wanted.get(key)?.abort()
    wanted.delete(key)
    const url = fetched.value.get(key)
    if (url?.startsWith('blob:')) URL.revokeObjectURL(url)
    fetched.value.delete(key)
  }

  async function fetchPicture(a: MediaAsset) {
    const key = keyOf(a)
    const left = new AbortController()
    wanted.set(key, left)
    for (let tries = 1; !left.signal.aborted; tries++) {
      try {
        const picture = await inTurn(async () => (left.signal.aborted ? null : await api.assetPreview(a.id, left.signal)))
        // No picture is a redirect: storage that serves its own files (a CDN)
        // still has it at its address.
        if (!left.signal.aborted) fetched.value.set(key, picture ? URL.createObjectURL(picture) : publicUrl(a))
        return
      } catch (e) {
        const seconds = retryAfter(e)
        if (seconds === null || tries === TRIES) {
          // Asked for again the next time the list is loaded.
          if (!left.signal.aborted) wanted.delete(key)
          return
        }
        await new Promise((resolve) => setTimeout(resolve, seconds * 1000))
      }
    }
  }

  watch(
    assets,
    (list) => {
      const binned = list.filter((a) => a.kind === 'image' && a.deletedAt)
      const keep = new Set(binned.map(keyOf))
      for (const key of [...wanted.keys()]) if (!keep.has(key)) drop(key)
      for (const a of binned) if (!wanted.has(keyOf(a))) void fetchPicture(a)
    },
    { immediate: true },
  )
  onBeforeUnmount(() => [...wanted.keys()].forEach(drop))

  return (a: MediaAsset): string | undefined => {
    if (a.kind !== 'image') return undefined
    return a.deletedAt ? fetched.value.get(keyOf(a)) : publicUrl(a)
  }
}
