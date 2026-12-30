// Webhook targets: what a row says, the form's state and the request body built
// from it. Kept out of the page so the write-only rules can be tested without a
// browser.
import type { LampState, Translate } from '~/utils/shell'

export type WebhookBodyMode = 'json' | 'empty' | 'github_dispatch'

/** The last call to a target, and how it went. */
export interface WebhookCall {
  at: string
  /** 'pending' when it failed and is tried again. */
  state: 'pending' | 'succeeded' | 'failed'
  /** The HTTP status; null when nothing answered. */
  status: number | null
  error?: string
  attempts: number
}

/** What a Publisher is told of a webhook. */
export interface WebhookStatus {
  id: string
  name: string
  canRun: boolean
  lastCall: { at: string; succeeded: boolean } | null
}

export interface WebhookTarget {
  id: string
  name: string
  url: string
  enabled: boolean
  events: string[]
  contentTypes: string[]
  bodyMode: WebhookBodyMode
  hasSecret: boolean
  secretHint: string
  headerName: string
  headerHint: string
  /** Null before the first. */
  lastCall: WebhookCall | null
  createdAt: string
  updatedAt: string
}

/** A target with its new signing secret, which is in no other answer. */
export interface WebhookWithSecret extends WebhookTarget {
  secret?: string
}

/** What one build hook that is on listens for; no types means every one. */
export interface SiteBuild {
  events: string[]
  contentTypes: string[]
}

export interface WebhookList {
  webhooks: WebhookTarget[]
  events: string[]
  canStoreSecrets: boolean
  maxWebhooks: number
}

export interface WebhookForm {
  id: string // '' = a new target
  name: string
  url: string
  enabled: boolean
  events: string[]
  contentTypes: string[]
  bodyMode: WebhookBodyMode
  headerName: string
  /** Typed by the person; the server never returns it. */
  headerValue: string
}

export function emptyForm(): WebhookForm {
  return {
    id: '',
    name: '',
    url: '',
    enabled: true,
    events: ['published', 'unpublished'],
    contentTypes: [],
    bodyMode: 'empty',
    headerName: '',
    headerValue: '',
  }
}

export function formFrom(t: WebhookTarget): WebhookForm {
  return {
    id: t.id,
    name: t.name,
    url: t.url,
    enabled: t.enabled,
    events: [...t.events],
    contentTypes: [...t.contentTypes],
    bodyMode: t.bodyMode,
    headerName: t.headerName,
    headerValue: '',
  }
}

/**
 * The request body for a create or an update. A blank header value is LEFT OUT,
 * which the server reads as "keep what is stored".
 */
export function toInput(f: WebhookForm): Record<string, unknown> {
  const body: Record<string, unknown> = {
    name: f.name.trim(),
    url: f.url.trim(),
    enabled: f.enabled,
    events: f.events,
    contentTypes: f.contentTypes,
    bodyMode: f.bodyMode,
    headerName: f.headerName.trim(),
  }
  if (f.headerName.trim() !== '' && f.headerValue !== '') body.headerValue = f.headerValue
  return body
}

/** The host of an address, '' while it is none. Only the host is shown in a
 *  list: a build hook's address can carry its token. */
export const hostOf = (url: string) => URL.parse(url.trim())?.host ?? ''

/** Whether the stored header value must be typed again: it was given for one
 *  server and is not sent to another. */
export const needsHeaderAgain = (f: WebhookForm, stored?: WebhookTarget) =>
  !!stored?.headerName && f.headerName.trim() !== '' && f.headerValue === '' && (hostOf(f.url) !== hostOf(stored.url) || f.headerName.trim() !== stored.headerName)

export function kindLabel(t: Translate, mode: WebhookBodyMode): string {
  return { empty: t('Build hook'), json: t('Signed JSON'), github_dispatch: t('GitHub workflow') }[mode]
}

export function eventLabel(t: Translate, event: string): string {
  const labels: Record<string, string> = {
    published: t('Published'),
    unpublished: t('Unpublished'),
    deleted: t('Deleted'),
    draft_saved: t('Draft saved'),
    test: t('Test'),
    run: t('Run now'),
  }
  return labels[event] ?? event
}

/** The lamp and the words of the last call: "200 · 2 hours ago". */
export function lastCallLine(t: Translate, ago: (iso: string) => string, call: WebhookCall): { state: LampState; label: string } {
  const parts = [call.status ? String(call.status) : t('No answer'), ago(call.at)]
  if (call.attempts > 1) parts.push(t('{n} tries', { n: call.attempts }))
  if (call.state === 'pending') parts.push(t('trying again'))
  return { state: call.state === 'succeeded' ? 'published' : 'failed', label: parts.join(' · ') }
}

export interface WebhookDelivery {
  id: string
  webhookId: string
  state: 'pending' | 'succeeded' | 'failed'
  attempts: number
  /** How many changes went out in this one call. */
  changes?: number
  nextAttemptAt?: string
  lastStatus?: number
  lastError: string
  lastDurationMs?: number
  createdAt: string
  updatedAt: string
  completedAt?: string
  event: {
    id: string
    type: string
    contentType: string
    documentId?: string
    slug: string
    version: number
    occurredAt: string
  }
}

/** One line for the result column of the delivery log. */
export function deliveryResult(d: WebhookDelivery): string {
  if (d.lastStatus != null) return d.lastError && !d.lastError.startsWith('http ') ? `${d.lastStatus} ${d.lastError}` : String(d.lastStatus)
  return d.lastError
}
