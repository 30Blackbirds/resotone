// The project's pages as the Link fields of one form offer them. They are read
// once, when the first field needs them, and shared by every field in the
// form, those inside components too. A new form reads them again.
import type { InjectionKey, Ref } from 'vue'
import type { TreeItem } from '~/utils/editor/types'

interface Pages {
  pages: Ref<TreeItem[]>
  loading: Ref<boolean>
  /** Reads the pages, once. After a failure the next call tries again. */
  read: () => Promise<void>
}

const PAGES: InjectionKey<Pages> = Symbol('pages')

export function usePages(): Pages {
  const outer = inject(PAGES, null)
  if (outer) return outer
  const { editor } = useResonans()
  const pages = ref<TreeItem[]>([])
  const loading = ref(false)
  let done = false
  const own: Pages = {
    pages,
    loading,
    async read() {
      if (done || loading.value) return
      loading.value = true
      try {
        pages.value = await editor.tree()
        done = true
      } catch {
        // The field still shows its link; opening the list tries again.
      } finally {
        loading.value = false
      }
    },
  }
  provide(PAGES, own)
  return own
}
