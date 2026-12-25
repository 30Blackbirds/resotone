// A dialog that asks before it changes something: it reads the thing again
// when it opens, so the question and the version it is answered for are of
// now, and stays open with the reason when the change is refused. When that
// is because somebody else changed it, it is `stale` until load() reads it
// again.
import type { Ref } from 'vue'
import { errorStatus } from '~/utils/shell'

export function useConfirmed<T>(open: Ref<boolean>, read: () => Promise<T>, refusal: (e: unknown) => string) {
  const item = shallowRef<T | null>(null)
  const busy = ref(false)
  const error = ref('')
  const stale = ref(false)

  async function load() {
    item.value = null
    stale.value = false
    error.value = ''
    try {
      const fresh = await read()
      if (open.value) item.value = fresh
    } catch (e) {
      error.value = refusal(e)
    }
  }
  watch(open, (o) => o && void load(), { immediate: true })

  /** Does it, and closes; `change` answers false when the person stayed. */
  async function run(change: (item: T) => Promise<unknown>) {
    if (!item.value || busy.value || stale.value) return
    busy.value = true
    error.value = ''
    try {
      if ((await change(item.value)) !== false) open.value = false
    } catch (e) {
      stale.value = errorStatus(e) === 412
      error.value = refusal(e)
    } finally {
      busy.value = false
    }
  }

  return { item, busy, error, stale, load, run }
}
