// The documents that ids point to, for the links and references of one form.
// Ids asked for together are read in one call, and each only once: the panel
// asks for all of a page's when it opens, and the fields inside share the
// answers. A form on its own reads what its fields ask for.
import type { InjectionKey } from 'vue'
import type { Target } from '~/utils/editor/targets'
import type { TreeItem } from '~/utils/editor/types'

/** The most ids of one call, the API's own limit. */
const MOST = 100
const ID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i

interface Targets {
  /** What an id points to; undefined until it is known. */
  get: (id: string) => Target | undefined
  /** Remembers a document that was just chosen. */
  keep: (item: TreeItem) => void
}

const TARGETS: InjectionKey<Targets> = Symbol('targets')

export function useTargets(): Targets {
  const outer = inject(TARGETS, null)
  if (outer) return outer
  const { editor } = useResonans()
  const found = shallowReactive(new Map<string, Target>())
  const asked = new Set<string>()
  let waiting: string[] = []

  async function read(ids: string[]) {
    try {
      const here = await editor.tree({ ids, globals: true })
      for (const id of ids) found.set(id, here.find((d) => d.id === id.toLowerCase()) ?? 'gone')
    } catch {
      for (const id of ids) found.set(id, 'unread')
    }
  }
  function readAll() {
    const ids = waiting
    waiting = []
    for (let i = 0; i < ids.length; i += MOST) void read(ids.slice(i, i + MOST))
  }

  const own: Targets = {
    get(id) {
      // A reference was once typed by hand: what is no id is no document.
      if (!ID.test(id)) return 'gone'
      if (!asked.has(id)) {
        asked.add(id)
        if (waiting.push(id) === 1) queueMicrotask(readAll)
      }
      return found.get(id)
    },
    keep(item) {
      asked.add(item.id)
      found.set(item.id, item)
    },
  }
  provide(TARGETS, own)
  return own
}
