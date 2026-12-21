// Words the editor's helpers return and the components translate with
// t(message). Listed here as literal t() calls so the interface-language test
// (app/i18n/i18n.test.ts) holds each of them to a Danish translation.
const t = (s: string) => s

export const EDITOR_MESSAGES = [
  // status.ts
  t('Draft'), t('Published'), t('Changed'), t('Scheduled'), t('Schedule failed'),
  // history.ts
  t('Created'), t('Saved'), t('Unpublished'), t('Changes discarded'), t('Restored'), t('Published on schedule'),
  // errors.ts
  t('Could not save, your changes are kept'), t('No connection, try again'),
  t('Someone else saved this page while you edited it'), t('You do not have permission to do this'),
  t('Could not publish, try again'), t('Could not send the comment, try again'),
  // schedule.ts
  t('Enter a date and a time'), t('Pick a time in the future'),
  // useDraftEditor.ts
  t('Saved as draft'), t('Already published'), t('Scheduled'), t('Schedule cancelled'),
  // comments.ts
  t('just now'), t('page'),
]
