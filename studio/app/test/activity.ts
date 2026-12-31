// A row of Activity for a test: a page that someone saved, and what differs.
import type { ActivityEntry } from '~/utils/activity/entries'
import { album, person } from '../../test/fake'

type Over = Partial<Omit<ActivityEntry, 'target'>> & { target?: Partial<ActivityEntry['target']> }
export const activity = (action = 'document.draft_saved', { target, ...over }: Over = {}): ActivityEntry => ({
  id: action,
  at: '2026-12-24T12:00:00Z',
  action,
  kind: 'pages',
  count: 1,
  actor: { type: 'person', person: { id: 'u1', name: person(0).name } },
  details: {},
  ...over,
  target: { type: 'document', id: 'd1', title: album(0).title, exists: true, subtype: 'page', ...target },
})
