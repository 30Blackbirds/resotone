// What the page tree shows only some of (US-R127), kept in this browser for
// each project. What was searched for is not kept: it can be anything, also the
// name of a person.
import { isPagesShown, type PagesShown } from '~/utils/activity/project'

export interface TreeFilter {
  type: string
  /** A page has all of them. */
  tags: string[]
  /** Only what waits for a review, or is not live as it is. */
  show: TreeShow
}

/** Empty is every page. */
export type TreeShow = '' | 'waiting' | PagesShown

const key = (project: string) => `resotone.pageFilter.${project}`

/** The filter that was left on; null when none was ever set here. */
export function keptFilter(project: string, store: Storage | null = globalThis.localStorage ?? null): TreeFilter | null {
  try {
    const kept = JSON.parse(store?.getItem(key(project)) ?? 'null') as Partial<TreeFilter> | null
    if (!kept) return null
    return {
      type: typeof kept.type === 'string' ? kept.type : '',
      tags: Array.isArray(kept.tags) ? kept.tags.filter((x) => typeof x === 'string') : [],
      show: kept.show === 'waiting' || isPagesShown(kept.show) ? kept.show : '',
    }
  } catch {
    return null
  }
}

export function keepFilter({ type, tags, show }: TreeFilter, project: string, store: Storage | null = globalThis.localStorage ?? null): void {
  store?.setItem(key(project), JSON.stringify({ type, tags, show }))
}
