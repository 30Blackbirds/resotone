// Webhook targets: the form's state and the request body built from it. Kept
// out of the page so the write-only rules can be tested without a browser.

export type WebhookBodyMode = 'json' | 'empty' | 'github_dispatch'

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
  createdAt: string
  updatedAt: string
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
  // Typed by the admin; never filled from the server, which does not return them.
  secret: string
  removeSecret: boolean
  headerName: string
  headerValue: string
}

export function emptyForm(): WebhookForm {
  return {
    id: '',
    name: '',
    url: '',
    enabled: true,
    events: ['published', 'unpublished', 'deleted'],
    contentTypes: [],
    bodyMode: 'json',
    secret: '',
    removeSecret: false,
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
    secret: '',
    removeSecret: false,
    headerName: t.headerName,
    headerValue: '',
  }
}

/**
 * The request body for a create or an update. A blank secret or header value is
 * LEFT OUT, which the server reads as "keep what is stored"; sending '' would
 * remove the secret. Removing is its own explicit choice.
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
  if (f.removeSecret) body.secret = ''
  else if (f.secret !== '') body.secret = f.secret
  if (f.headerName.trim() !== '' && f.headerValue !== '') body.headerValue = f.headerValue
  return body
}

export interface WebhookDelivery {
  id: string
  webhookId: string
  state: 'pending' | 'succeeded' | 'failed'
  attempts: number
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
