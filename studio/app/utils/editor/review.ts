// The words of a page's review (US-R164 to US-R166). What may be done is for
// the API to decide; this only says it.
import type { EditorDocument, ReviewState } from './types'
import type { Translate } from '~/utils/shell'

export function reviewLabel(t: Translate, state: ReviewState): string {
  return { in_review: t('In review'), sent_back: t('Sent back'), approved: t('Approved') }[state]
}

/** The state to show beside the lamp: an approval of an earlier version is none. */
export function shownReview(doc: Pick<EditorDocument, 'review'>): ReviewState | undefined {
  return doc.review?.changed ? undefined : doc.review?.state
}

/** What the note over a page says. */
export interface Note {
  /** Who it is about; none when it is about the page itself. */
  who?: string
  heading: string
  /** The name to show beside the time, when the heading does not say it. */
  by?: string
  when?: string
  /** What someone wrote. */
  message?: string
  /** What it means, or what comes next. */
  next?: string
  /** Asking for a review again is what comes next. */
  again?: boolean
}

export function reviewNote(t: Translate, doc: EditorDocument, can: { edit: boolean; publish: boolean }): Note | null {
  const r = doc.review
  const someone = (name?: string) => name || t('Someone')
  const needed = t('Someone other than the last person who changed it must approve it before it is published.')
  if (!r) return doc.approvalMissing ? { heading: t('This page is not approved'), next: needed } : null
  switch (r.state) {
    case 'in_review':
      return {
        who: someone(r.sentByName),
        heading: t('{name} sent this page for review', { name: someone(r.sentByName) }),
        when: r.sentAt,
        message: r.message,
        next: r.askedName ? t('{name} is asked to look at it.', { name: r.askedName }) : undefined,
      }
    case 'sent_back':
      return { who: someone(r.answeredByName), heading: t('{name} sent this page back', { name: someone(r.answeredByName) }), when: r.answeredAt, message: r.reason }
    case 'approved': {
      const name = someone(r.answeredByName)
      if (!r.changed) {
        return { who: name, heading: t('Approved by {name}', { name }), when: r.answeredAt, next: doc.approvalMissing ? needed : t('Ready to publish.'), again: doc.approvalMissing && can.edit }
      }
      const earlier = t('{name} approved an earlier version.', { name })
      const then = !can.edit ? '' : doc.approvalMissing ? t('Send it for review again before it is published.') : can.publish ? t('You can publish, or send it for review again.') : t('Send it for review again.')
      const by = someone(doc.changedByName)
      return { who: by, by, heading: t('Changed since it was approved'), when: doc.changedAt, next: `${earlier} ${then}`.trim(), again: can.edit }
    }
  }
}
