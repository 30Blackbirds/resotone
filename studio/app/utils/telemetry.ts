// Studio's named events (platform-standards §3: `domain.action`, no personal
// data, no content). Studio has no metrics pipeline of its own, so an event is
// a Sentry breadcrumb: it travels with an unexpected error when one is sent,
// and is nothing when Sentry is off. Attributes are names and counts only,
// never a query, a title, an address or an id of a person.
import { addBreadcrumb } from '@sentry/vue'

export type EventName =
  | 'account.language_chosen'
  | 'account.second_step_started'
  | 'shell.section_opened'
  | 'shell.overlay_opened'
  | 'shell.overlay_closed'
  | 'shell.new_menu_item_chosen'
  | 'shell.shortcuts_opened'
  | 'shell.shortcut_used'
  | 'search.opened'
  | 'search.result_chosen'
  | 'search.action_run'
  | 'organisation.switched'
  | 'project.switched'
  | 'help.link_opened'
  | 'help.api_reference_opened'
  | 'help.report_opened'
  | 'help.support_opened'
  | 'editor.save_refused'
  | 'media.upload_started'
  | 'global.opened'
  | 'global.draft_saved'
  | 'global.published'
  | 'global.changes_discarded'
  | 'global.version_restored'
  | 'global.navigation_created'
  | 'global.navigation_renamed'
  | 'navigation.item_added'
  | 'navigation.item_removed'
  | 'navigation.reordered'
  | 'components.viewed'
  | 'components.unused_listed'
  | 'component.created'
  | 'component.renamed'
  | 'component.saved'
  | 'component.deleted'
  | 'component.delete_refused'
  | 'field.added'
  | 'field.updated'
  | 'field.reordered'
  | 'field.renamed'
  | 'field.type_changed'
  | 'field.deleted'
  | 'media.alt_required'
  | 'apikey.created'
  | 'apikey.revoked'

export function track(name: EventName, data?: Record<string, string | number>): void {
  addBreadcrumb({ category: 'studio', message: name, data, level: 'info' })
}
