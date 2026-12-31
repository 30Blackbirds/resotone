// What a row of Activity says. Every action the server writes has a sentence
// here (internal/activity/actions.go); said.test.ts fails when one has none.
import type { Translate } from '~/utils/shell'
import { orgRoleLabel, projectRoleLabel } from '~/utils/workspace'
import type { ActivityEntry } from './entries'

/** A sentence with {who}, {thing} and {page} left in it, and what they are. */
export interface Said {
  text: string
  who: string
  thing: string
  page: string
}

type Say = (t: Translate, e: ActivityEntry) => string

const file = (t: Translate, type?: string) =>
  ({ image: t('an image'), video: t('a video'), audio: t('an audio file'), document: t('a document') })[type ?? ''] ?? t('a file')

const count = (e: ActivityEntry) => e.details.count ?? 0

const folder = {
  created: (t: Translate) => t('{who} created the folder {thing}'),
  renamed: (t: Translate) => t('{who} renamed the folder {thing}'),
  deleted: (t: Translate) => t('{who} deleted the folder {thing}'),
}

const saved: Say = (t, e) => (e.count > 1 ? t('{who} saved {thing} {n} times', { n: e.count }) : t('{who} saved {thing}'))

function failed(t: Translate, e: ActivityEntry): string {
  const { status } = e.details
  const build = e.target.subtype === 'empty'
  // A Publisher is not told the status, and 0 is no answer at all.
  let text = build ? t('Build hook {thing} failed') : t('Webhook {thing} failed')
  if (status) text = build ? t('Build hook {thing} failed with {status}', { status: String(status) }) : t('Webhook {thing} failed with {status}', { status: String(status) })
  else if (status === 0) text = build ? t('Build hook {thing} failed with no answer') : t('Webhook {thing} failed with no answer')
  if (!e.pages?.length) return text
  const n = count(e) - 1
  return `${text} ${n > 0 ? t('after publishing {page} and {n} more', { n }) : t('after publishing {page}')}`
}

/** Whoever accepted an invitation was added by themselves. */
const added = (t: Translate, { actor, target }: ActivityEntry, role: string) =>
  actor.person && actor.person.id === target.id ? t('{who} joined as {role}', { role }) : t('{who} added {thing} as {role}', { role })

export const SENTENCES: Readonly<Record<string, Say>> = {
  'document.created': (t) => t('{who} created {thing}'),
  'document.draft_saved': saved,
  'document.published': (t) => t('{who} published {thing}'),
  'document.unpublished': (t) => t('{who} unpublished {thing}'),
  'document.scheduled': (t) => t('{who} scheduled {thing}'),
  'document.schedule_cancelled': (t) => t('{who} cancelled the schedule of {thing}'),
  'document.changes_discarded': (t) => t('{who} discarded the changes to {thing}'),
  'document.version_restored': (t) => t('{who} restored an earlier version of {thing}'),
  'document.slug_changed': (t) => t('{who} changed the address of {thing}'),
  'document.renamed': (t) => t('{who} renamed {thing}'),
  'document.moved': (t) => t('{who} moved {thing}'),
  'document.tags_changed': (t) => t('{who} changed the tags of {thing}'),
  'document.duplicated': (t) => t('{who} duplicated {thing}'),
  'document.deleted': (t) => t('{who} moved {thing} to the bin'),
  'document.restored': (t) => t('{who} restored {thing} from the bin'),
  'document.purged': (t) => t('{who} deleted {thing} permanently'),

  'review.sent': (t) => t('{who} sent {thing} for review'),
  'review.approved': (t) => t('{who} approved {thing}'),
  'review.sent_back': (t) => t('{who} sent {thing} back'),

  'folder.created': folder.created,
  'folder.renamed': folder.renamed,
  'folder.deleted': folder.deleted,

  'comment.created': (t) => t('{who} commented on {thing}'),
  'comment.replied': (t) => t('{who} replied to a comment on {thing}'),
  'comment.edited': (t) => t('{who} edited a comment on {thing}'),
  'comment.deleted': (t) => t('{who} deleted a comment on {thing}'),
  'comment.resolved': (t) => t('{who} resolved a comment on {thing}'),
  'comment.reopened': (t) => t('{who} reopened a comment on {thing}'),

  'media.uploaded': (t, e) => (e.count > 1 ? t('{who} uploaded {n} files', { n: e.count }) : t('{who} uploaded {file}', { file: file(t, e.details.type) })),
  'media.updated': (t) => t('{who} changed the details of a file'),
  'media.moved': (t) => t('{who} moved a file to another folder'),
  'media.replaced': (t, e) => t('{who} replaced {file}', { file: file(t, e.details.type) }),
  'media.deleted': (t) => t('{who} moved a file to the bin'),
  'media.restored': (t) => t('{who} restored a file from the bin'),
  'media.purged': (t) => t('{who} deleted a file permanently'),
  'media.folder_created': folder.created,
  'media.folder_renamed': folder.renamed,
  'media.folder_deleted': folder.deleted,

  'component.created': (t) => t('{who} created the component {thing}'),
  'component.updated': (t) => t('{who} changed the component {thing}'),
  'component.renamed': (t) => t('{who} renamed the component {thing}'),
  'component.deleted': (t) => t('{who} deleted the component {thing}'),
  'field.added': (t, e) => t('{who} added the field {field} to {thing}', { field: e.details.field ?? '' }),
  'field.renamed': (t, e) => t('{who} renamed the field {from} to {to} in {thing}', { from: e.details.from ?? '', to: e.details.to ?? '' }),
  'field.type_changed': (t, e) => t('{who} changed the type of the field {field} in {thing}', { field: e.details.field ?? '' }),
  'field.deleted': (t, e) => t('{who} deleted the field {field} from {thing}', { field: e.details.field ?? '' }),
  'field.restored': (t, e) => t('{who} restored the field {field} in {thing}', { field: e.details.field ?? '' }),

  'list.created': (t) => t('{who} created the list {thing}'),
  'list.renamed': (t) => t('{who} renamed the list {thing}'),
  'list.deleted': (t) => t('{who} deleted the list {thing}'),
  'list.entries_added': (t, e) => (count(e) === 1 ? t('{who} added an entry to the list {thing}') : t('{who} added {n} entries to the list {thing}', { n: count(e) })),
  'list.entry_updated': (t) => t('{who} changed an entry in the list {thing}'),
  'list.entry_moved': (t) => t('{who} moved an entry in the list {thing}'),
  'list.entry_deleted': (t) => t('{who} deleted an entry from the list {thing}'),
  'list.imported': (t, e) => (count(e) === 1 ? t('{who} imported an entry into the list {thing}') : t('{who} imported {n} entries into the list {thing}', { n: count(e) })),
  'tag.created': (t) => t('{who} created the tag {thing}'),
  'tag.renamed': (t) => t('{who} renamed the tag {thing}'),
  'tag.deleted': (t) => t('{who} deleted the tag {thing}'),

  'global.draft_saved': saved,
  'global.published': (t) => t('{who} published {thing}'),
  'global.changes_discarded': (t) => t('{who} discarded the changes to {thing}'),
  'global.version_restored': (t) => t('{who} restored an earlier version of {thing}'),
  'global.renamed': (t) => t('{who} renamed {thing}'),
  'global.navigation_created': (t) => t('{who} added the navigation {thing}'),
  'global.navigation_renamed': (t) => t('{who} renamed the navigation {thing}'),
  'global.navigation_removed': (t) => t('{who} removed the navigation {thing}'),

  'project.updated': (t) => t('{who} changed the settings of the project'),
  'project.languages_changed': (t) => t('{who} changed the languages of the project'),
  'project.media_rules_changed': (t) => t('{who} changed the rules for media'),
  'project.preview_addresses_set': (t) => t('{who} changed the preview addresses'),
  'project.approval_required_set': (t, e) => (e.details.required ? t('{who} turned on approval before publishing') : t('{who} turned off approval before publishing')),
  'project.exported': (t) => t('{who} exported the project'),
  'activity.exported': (t) => t('{who} exported the activity'),
  'project.duplicated': (t) => t('{who} duplicated the project'),
  'apikey.created': (t) => t('{who} created the API key {thing}'),
  'apikey.revoked': (t) => t('{who} revoked the API key {thing}'),

  'webhook.created': (t) => t('{who} added the webhook {thing}'),
  'webhook.updated': (t) => t('{who} changed the webhook {thing}'),
  'webhook.deleted': (t) => t('{who} deleted the webhook {thing}'),
  'webhook.secret_renewed': (t) => t('{who} made a new secret for the webhook {thing}'),
  'webhook.retried': (t) => t('{who} retried the webhook {thing}'),
  'webhook.run': (t) => t('{who} started a build with {thing}'),
  'webhook.failed': failed,

  'member.invited': (t) => t('{who} invited {thing}'),
  'member.added': (t, e) => added(t, e, projectRoleLabel(t, e.details.role ?? '')),
  'member.role_changed': (t, e) => t('{who} changed the role of {thing} to {role}', { role: projectRoleLabel(t, e.details.role ?? '') }),
  'member.disabled': (t) => t('{who} disabled {thing}'),
  'member.enabled': (t) => t('{who} enabled {thing}'),
  'member.removed': (t) => t('{who} removed {thing} from the project'),
  'member.left': (t) => t('{who} left the project'),

  'organisation.created': (t) => t('{who} created the organisation'),
  'organisation.renamed': (t) => t('{who} renamed the organisation'),
  'organisation.slug_changed': (t) => t('{who} changed the address of the organisation'),
  'organisation.deleted': (t) => t('{who} deleted the organisation'),
  'organisation.restored': (t) => t('{who} restored the organisation'),
  'organisation.member_added': (t, e) => added(t, e, orgRoleLabel(t, e.details.role ?? '')),
  'organisation.member_role_changed': (t, e) => {
    const role = orgRoleLabel(t, e.details.role ?? '')
    return e.details.from ? t('{who} changed the role of {thing} from {from} to {role}', { from: orgRoleLabel(t, e.details.from), role }) : t('{who} changed the role of {thing} to {role}', { role })
  },
  'organisation.member_disabled': (t) => t('{who} disabled {thing}'),
  'organisation.member_enabled': (t) => t('{who} enabled {thing}'),
  'organisation.member_removed': (t) => t('{who} removed {thing} from the organisation'),
  'organisation.member_left': (t) => t('{who} left the organisation'),
  'invitation.created': (t) => t('{who} invited {thing}'),
  'invitation.renewed': (t, e) => (e.details.role ? t('{who} sent an invitation again, now as {role}', { role: orgRoleLabel(t, e.details.role) }) : t('{who} sent an invitation again')),
  'invitation.revoked': (t) => t('{who} withdrew an invitation'),
  'invitation.accepted': (t, e) => (e.target.inviter ? t('{who} accepted an invitation from {thing}') : t('{who} accepted an invitation')),
  'invitation.declined': (t, e) => (e.target.inviter ? t('{who} declined an invitation from {thing}') : t('{who} declined an invitation')),
  'project.created': (t) => t('{who} created the project {thing}'),
  'project.renamed': (t) => t('{who} renamed the project {thing}'),
  'project.deleted': (t) => t('{who} deleted the project {thing}'),
  'project.restored': (t) => t('{who} restored the project {thing}'),
  'project.purged': (t) => t('{who} deleted the project {thing} permanently'),
  'project.moved': (t, e) => (e.details.direction === 'in' ? t('{who} moved the project {thing} to this organisation') : t('{who} moved the project {thing} to another organisation')),
}

/** What a row is about. An invitation is about the role it gives when it is
 *  made, and about who made it when it is answered: the address is not kept. */
function thingOf(t: Translate, { action, target, details }: ActivityEntry): string {
  if (target.type === 'person') return target.title || t('someone')
  if (target.type !== 'invitation') return target.title || t('Untitled')
  if (!details.role) return target.inviter ?? ''
  return t('someone as {role}', { role: (action === 'member.invited' ? projectRoleLabel : orgRoleLabel)(t, details.role) })
}

/** The sentence of a row. A server newer than this Studio can send an action
 *  it does not know. */
export function said(t: Translate, e: ActivityEntry): Said {
  const text = (SENTENCES[e.action] ?? ((t: Translate) => t('{who} changed {thing}')))(t, e)
  const how = { person: '', system: '', schedule: t('by schedule'), api_key: t('with an API key') }[e.actor.type]
  return {
    text: how ? `${text} ${how}` : text,
    who: e.actor.person?.name || (e.actor.type === 'system' ? t('The server') : t('Someone')),
    thing: thingOf(t, e),
    page: e.pages?.[0]?.title || t('Untitled'),
  }
}
