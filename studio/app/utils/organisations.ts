// The words about removing, deleting and moving people, organisations and
// projects, kept out of the components so each rule is tested without a
// browser.
import { slugify } from '@grundtone/utils'
import { errorCode, errorStatus, type Translate } from '~/utils/shell'

/** The longest address of an organisation or a project (orgs.ValidSlug). */
const MAX_ADDRESS = 40

/** The address proposed from a name. The cut may leave a dash last. */
export function addressFrom(name: string): string {
  return slugify(name).slice(0, MAX_ADDRESS).replace(/-+$/, '')
}

/** Why an address was refused, for under its field, or '' when the refusal is
 *  about something else. The name is checked before it is sent, so what is
 *  left for a 400 is the address. */
export function addressRefusal(t: Translate, e: unknown): string {
  if (errorCode(e) === 'address_taken') return t('This address is taken. Choose another.')
  return errorStatus(e) === 400
    ? t('Use 2 to 40 lowercase letters, digits and dashes, with no dash first or last. A few words are reserved.')
    : ''
}

/** Why an organisation takes no more projects, or '' when the refusal is about
 *  something else. */
export function noRoomRefusal(t: Translate, e: unknown): string {
  switch (errorCode(e)) {
    case 'organisation_deleted':
      return t('The organisation has just been deleted.')
    case 'too_many_projects':
      return t('The organisation has as many projects as it can have. The administrator of this installation can raise the limit.')
    case 'single_project':
      return t('This installation runs one project.')
  }
  return ''
}

/** Why a change to an organisation, a project or their people was refused,
 *  with what to do about it. */
export function changeRefusal(t: Translate, e: unknown): string {
  const noRoom = noRoomRefusal(t, e)
  if (noRoom) return noRoom
  switch (errorCode(e)) {
    case 'last_owner':
      return t('An organisation always has an owner. Promote another owner first, or delete the organisation.')
    case 'members_missing':
      return t('The members of the project have changed. Check who must be added, and try again.')
    case 'project_exporting':
      return t('The project is being exported. Delete it when the export is done.')
    case 'project_duplicating':
      return t('The project is being duplicated. Try again when the copy is done.')
    case 'project_copying':
      return t('The project is being copied. Try again when it is ready.')
    case 'project_moved':
      return t('The project has just been moved to another organisation.')
  }
  switch (errorStatus(e)) {
    case 403:
      return t('You may not do this. Ask an owner of the organisation.')
    case 404:
      return t('It is no longer there, or you no longer have access to it.')
    case 412:
      return t('Changed by someone else. Reload, and check it before you go on.')
  }
  return t('Something went wrong. Try again.')
}

/** Whether, and for how long, what is deleted can be restored. `days` is the
 *  installation's; 0 keeps it, undefined is not known. */
export function restoreNote(t: Translate, days: number | undefined): string {
  if (days === undefined) return t('An owner can restore it through the API for a limited time, and so can the administrator of this installation.')
  if (days === 0) return t('An owner can restore it through the API until the administrator of this installation removes it for good.')
  return t('An owner can restore it through the API for {days} days, and so can the administrator of this installation. After that it is gone for good.', { days })
}

/** The addresses in a comma-separated field, each once, and the parts that are
 *  not an email address. */
export function emailList(text: string): { emails: string[]; wrong: string[] } {
  const parts = [...new Set(text.split(/[,;\s]+/).filter(Boolean))]
  const ok = (p: string) => /^[^@]+@[^@]+$/.test(p)
  return { emails: parts.filter(ok), wrong: parts.filter((p) => !ok(p)) }
}
