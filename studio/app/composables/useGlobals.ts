// The Global settings calls (US-R150–R156) on one request function, so a test
// can pass its own. A global is named by its component; draftApi() fits a
// global to useDraftEditor, which then saves, publishes, discards and
// restores it exactly as it does a page.
import type { Request } from './useLists'
import type { DraftApi } from './useDraftEditor'
import type { Global } from '~/utils/globals'
import { ownZone } from '~/utils/zonedTime'
import type { EditorDocument, HistoryEntry } from '~/utils/editor/types'

const enc = encodeURIComponent

export function globalsClient(request: Request) {
  const json = { 'Content-Type': 'application/json' }
  const at = (name: string, rest = '') => `/api/v1/globals/${enc(name)}${rest}`
  return {
    list: () => request<{ globals: Global[] }>('/api/v1/globals').then((r) => r.globals),
    get: (name: string) => request<Global>(at(name)),
    addNavigation: (name: string) =>
      request<Global>('/api/v1/globals', { method: 'POST', body: { name, kind: 'navigation' }, headers: json }),
    rename: (name: string, to: string) => request<Global>(at(name), { method: 'PATCH', body: { name: to }, headers: json }),
    removeNavigation: (name: string) => request<void>(at(name), { method: 'DELETE' }),
    history: (name: string, before?: number, limit = 30) =>
      request<{ versions: HistoryEntry[] }>(at(name, `/versions?limit=${limit}${before ? `&before=${before}` : ''}`)).then(
        (r) => r.versions,
      ),

    /** The draft actions of one global, for useDraftEditor. The id it passes
     *  is the component's name. Scheduling is not offered for globals. */
    draftApi(): DraftApi {
      return {
        draft: (name) => request<Global>(at(name)).then((g) => g.document),
        saveDraft: (name, input) =>
          request<EditorDocument>(at(name, '/draft'), {
            method: 'PUT',
            body: { body: input.body, baseVersion: input.baseVersion },
            headers: json,
          }),
        publish: (name, baseVersion) =>
          request<{ document: EditorDocument; alreadyPublished: boolean }>(at(name, '/publish'), {
            method: 'POST',
            body: { baseVersion },
            headers: json,
          }),
        unpublish: () => Promise.reject(new Error('global settings are not unpublished')),
        discard: (name, baseVersion) => request<EditorDocument>(at(name, '/discard'), { method: 'POST', body: { baseVersion }, headers: json }),
        restore: (name, version, baseVersion) =>
          request<EditorDocument>(at(name, `/versions/${version}/restore`), {
            method: 'POST',
            body: { timeZone: ownZone(), baseVersion },
            headers: json,
          }),
        schedule: () => Promise.reject(new Error('global settings are not scheduled')),
        cancelSchedule: () => Promise.reject(new Error('global settings are not scheduled')),
      }
    },
  }
}

export type GlobalsClient = ReturnType<typeof globalsClient>

export function useGlobals(): GlobalsClient {
  return globalsClient(useResonans().request as Request)
}
