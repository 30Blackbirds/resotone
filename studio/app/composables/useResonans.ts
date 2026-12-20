// useResonans — the typed client for the Resotone backend (/api/v1). The Studio
// is schema-driven: it fetches the registry and renders nav + forms from it, so
// there are no hardcoded content types here.

import type { WebhookDelivery, WebhookList, WebhookTarget } from '~/utils/webhooks'
import type {
  Comment, DraftInput, EditorDocument, HistoryEntry, Member, Schedule, TreeItem,
} from '~/utils/editor/types'

export type FieldType =
  | 'string'
  | 'text'
  | 'richtext'
  | 'number'
  | 'boolean'
  | 'date'
  | 'datetime'
  | 'url'
  | 'enum'
  | 'mediaEmbed'
  | 'asset'
  | 'reference'
  | 'blocks'
  | 'array'

export interface Field {
  name: string
  type: FieldType
  i18n?: boolean
  required?: boolean
  allow?: string[]
  ref?: string
  of?: Field[]
  items?: FieldType
  options?: string[]
  schemes?: string[]
  hosts?: string[]
  pattern?: string
  format?: string
}

// GET /api/v1/me: who is signed in, their organisations and the projects they
// can open in each.
export interface MeProject {
  id: string
  name: string
  slug: string
  role: string
  via: 'direct' | 'organisation'
}
export interface MeOrganisation {
  id: string
  name: string
  slug: string
  role: string
  status: string
  projects: MeProject[]
}
/** A Resotone account as its owner sees it. provider is 'resotone' for an
 *  account made here; anything else is managed by a sign-in provider. */
export interface Account {
  provider: string
  name: string
  email: string
  /** A new address waiting for its confirmation link. */
  pendingEmail?: string
}

/** A change to one's own account. The current password is always required. */
export interface AccountChange {
  name?: string
  email?: string
  currentPassword: string
  newPassword?: string
  signOutOthers: boolean
}

/** What accepting an invitation gave. */
export interface Acceptance {
  orgId: string
  orgRole: string
  granted: { projectId: string; projectName?: string; role: string }[]
  skipped: { projectId: string; projectName?: string; role: string }[]
}

export interface Me {
  person: { id: string; displayName: string; email?: string }
  orgs: MeOrganisation[]
  invitations: { id: string; orgId: string; orgName: string }[]
  truncated?: boolean
}

export interface SpaceUser {
  id: string
  displayName: string
  email?: string
  status: string
  role: string
  createdAt: string
  lastLoginAt?: string
}

// An invitation: a role waiting for the first login of whoever the identity
// provider verifies has this address (ADR 0002).
export interface Invitation {
  id: string
  email: string
  role: string
  status: 'pending' | 'accepted' | 'revoked' | 'expired'
  createdAt: string
  expiresAt: string
  acceptedAt?: string
  revokedAt?: string
}

export interface ApiKey {
  id: string
  name: string
  role: string
  createdAt: string
  lastUsedAt?: string
  expiresAt?: string
  revokedAt?: string
}

export interface DocType {
  type: string
  fields: Field[]
  list?: { columns?: string[] }
  // A singleton type has exactly one document, at the fixed `slug`.
  singleton?: boolean
  slug?: string
}

export interface BlockType {
  name: string
  fields: Field[]
}

export interface Schema {
  docTypes: DocType[]
  blocks: BlockType[]
}

export interface Document {
  id: string
  tenantId: string
  dataset: string
  type: string
  slug: string
  title: string
  body: Record<string, unknown>
  status: 'draft' | 'published'
  publishedAt?: string
  createdAt: string
  updatedAt: string
  // Absent for a live document; set while it is in the bin.
  deletedAt?: string
}

export interface PreviewSettings {
  previewUrl: string
  // The ONLY origin the Studio exchanges postMessages with ("" = not usable).
  previewOrigin: string
  // URL stored AND preview tokens can be signed on the server.
  previewReady: boolean
}

export interface CreateInput {
  type: string
  slug: string
  title: string
  body?: Record<string, unknown>
}

export function useResonans() {
  const cfg = useRuntimeConfig()
  const base = (cfg.public.apiBase as string) || ''
  const devTenant = (cfg.public.devTenant as string) || ''
  const { activeId, projectId } = useSpaces()
  const auth = useAuth()

  function headers(extra: Record<string, string> = {}): Record<string, string> {
    const h: Record<string, string> = { ...extra }
    // 🔴 THE TWO WAYS IN ARE MUTUALLY EXCLUSIVE, AND THE SERVER AGREES.
    // Logged in (OIDC), every call goes through the editor's own server at
    // /proxy, which adds the bearer token there — this page never holds one,
    // and the proxy forwards no tenant header. With no OIDC configured we are
    // in dev mode and the tenant header is the only way in.
    if (auth.enabled.value) {
      // The one header that picks a project; the server checks the role in it.
      if (projectId.value) h['X-Resotone-Project'] = projectId.value
      return h
    }
    // Tenant = the ACTIVE SPACE (space ≡ tenant), falling back to
    // the configured dev-tenant. Dev-mode only: in prod the session/JWT supplies
    // the tenant and this header is ignored server-side.
    const tenant = activeId.value || devTenant
    if (tenant) h['X-Dev-Tenant'] = tenant
    return h
  }

  // No explicit `Promise<T>` return type: $fetch resolves to
  // TypedInternalResponse<…, T, "get">, which is T for these plain URLs but is
  // not assignable to Promise<T> by name. Inferring keeps the callers' types
  // without casting away the difference.
  async function req<T>(path: string, opts: Record<string, unknown> = {}) {
    // `headers` goes LAST: spread after `...opts`, a caller's own headers
    // (e.g. Content-Type) replaced the merged set and dropped the tenant header,
    // so every write with a body got 403 while every read worked.
    const prefix = auth.enabled.value ? '/proxy' : base
    try {
      return await $fetch<T>(`${prefix}${path}`, {
        credentials: 'include',
        ...opts,
        headers: headers(opts.headers as Record<string, string>),
      })
    } catch (e: unknown) {
      // 🔴 401 MEANS THE SESSION IS GONE, NOT "TRY AGAIN".
      // The editor's server already refreshes the token when it can; a 401
      // from /proxy is what is left when it could not. Show the login page,
      // with this page as the way back — never jump straight to the provider:
      // a call that 401s ON the login page would then loop (measured: it did).
      // A 403 is not a login problem — it is the role answering — and
      // surfaces as the error it is.
      const status = (e as { statusCode?: number; status?: number })?.statusCode ?? (e as { status?: number })?.status
      if (status === 401 && auth.enabled.value && globalThis.location.pathname !== '/login') {
        auth.user.value = null
        await navigateTo({ path: '/login', query: { next: globalThis.location.pathname + globalThis.location.search } })
      }
      throw e
    }
  }

  const json = { 'Content-Type': 'application/json' }
  const doc = (id: string, rest = '') => `/api/v1/documents/${encodeURIComponent(id)}${rest}`

  // The editor (M6): drafts that do not go live, publishing, history,
  // schedules, the page tree and comments.
  const editor = {
    tree: (f: { q?: string; type?: string } = {}) => {
      const q = new URLSearchParams()
      if (f.q) q.set('q', f.q)
      if (f.type) q.set('type', f.type)
      const qs = q.toString()
      return req<{ documents: TreeItem[] }>(`/api/v1/documents/tree${qs ? `?${qs}` : ''}`).then((r) => r.documents)
    },
    draft: (id: string) => req<EditorDocument>(doc(id, '/draft')),
    saveDraft: (id: string, input: DraftInput) =>
      req<EditorDocument>(doc(id, '/draft'), { method: 'PUT', body: input, headers: json }),
    publish: (id: string, baseVersion?: number) =>
      req<{ document: EditorDocument; alreadyPublished: boolean }>(doc(id, '/publish'), {
        method: 'POST', body: baseVersion ? { baseVersion } : {}, headers: json,
      }),
    unpublish: (id: string) => req<EditorDocument>(doc(id, '/unpublish'), { method: 'POST' }),
    discard: (id: string) => req<EditorDocument>(doc(id, '/discard'), { method: 'POST' }),
    duplicate: (id: string) => req<Document>(doc(id, '/duplicate'), { method: 'POST' }),
    history: (id: string, before?: number, limit = 30) =>
      req<{ versions: HistoryEntry[] }>(doc(id, `/versions?limit=${limit}${before ? `&before=${before}` : ''}`)).then(
        (r) => r.versions,
      ),
    restore: (id: string, version: number) =>
      req<EditorDocument>(doc(id, `/versions/${version}/restore`), { method: 'POST' }),
    json: (id: string, state: 'draft' | 'published', locale: string) =>
      req<Record<string, unknown>>(doc(id, `/json?state=${state}&locale=${encodeURIComponent(locale)}`)),
    schedule: (id: string, publishAt: string) =>
      req<Schedule>(doc(id, '/schedule'), { method: 'POST', body: { publishAt }, headers: json }),
    cancelSchedule: (id: string) => req(doc(id, '/schedule'), { method: 'DELETE' }),
    comments: (id: string) => req<{ comments: Comment[] }>(doc(id, '/comments')).then((r) => r.comments),
    comment: (id: string, input: { componentKey: string; text: string; mentions: string[] }) =>
      req<Comment>(doc(id, '/comments'), { method: 'POST', body: input, headers: json }),
    reply: (commentId: string, input: { text: string; mentions: string[] }) =>
      req<Comment>(`/api/v1/comments/${encodeURIComponent(commentId)}/replies`, { method: 'POST', body: input, headers: json }),
    setResolved: (commentId: string, resolved: boolean) =>
      req<Comment>(`/api/v1/comments/${encodeURIComponent(commentId)}/${resolved ? 'resolve' : 'reopen'}`, { method: 'POST' }),
    members: () => req<{ members: Member[] }>('/api/v1/members').then((r) => r.members),
  }

  return {
    editor,
    me: () => req<Me>('/api/v1/me'),
    // The signed-in person's own Resotone account (US-R010, US-R011).
    myAccount: () => req<Account>('/api/v1/me/account'),
    changeAccount: (change: AccountChange) => req<Account>('/api/v1/me/account', { method: 'PATCH', body: change }),
    // Accepts an invitation by its link, as the signed-in person.
    acceptInvitation: (token: string) =>
      req<Acceptance>(`/api/v1/invitation-links/${encodeURIComponent(token)}/accept`, { method: 'POST' }),
    schema: () => req<Schema>('/api/v1/schema'),
    // The bin is a separate axis from status, so it is a separate argument:
    // folding it into `status` would make "published" and "deleted" look like
    // alternatives when a deleted document keeps the status it had.
    deleteDocument: (id: string) => req<Document>(`/api/v1/documents/${id}`, { method: 'DELETE' }),
    restoreDocument: (id: string) => req<Document>(`/api/v1/documents/${id}/restore`, { method: 'POST' }),
    listDeletedDocuments: (type: string) =>
      req<{ documents: Document[] }>(
        `/api/v1/documents?type=${encodeURIComponent(type)}&deleted=only`,
      ).then((r) => r.documents),
    listDocuments: (type: string, status?: string) =>
      req<{ documents: Document[] }>(
        `/api/v1/documents?type=${encodeURIComponent(type)}${status ? `&status=${status}` : ''}`,
      ).then((r) => r.documents),
    getDocument: (id: string) => req<Document>(`/api/v1/documents/${id}`),
    createDocument: (input: CreateInput) =>
      req<Document>('/api/v1/documents', {
        method: 'POST',
        body: input,
        headers: { 'Content-Type': 'application/json' },
      }),
    updateDocument: (id: string, body: { type?: string; title?: string; body?: Record<string, unknown> }) =>
      req<Document>(`/api/v1/documents/${id}`, {
        method: 'PUT',
        body,
        headers: { 'Content-Type': 'application/json' },
      }),
    publishDocument: (id: string) =>
      req<Document>(`/api/v1/documents/${id}/publish`, { method: 'POST' }),
    listAssets: () =>
      req<{ assets: { id: string; filename: string; kind: string; mime: string; sizeBytes: number; width?: number; height?: number; url: string }[] }>(
        '/api/v1/assets',
      ).then((r) => r.assets),
    uploadAsset: (file: File) => {
      const fd = new FormData()
      fd.append('file', file)
      return req('/api/v1/assets', { method: 'POST', body: fd })
    },
    getPreviewSettings: () => req<PreviewSettings>('/api/v1/settings/preview'),
    putPreviewSettings: (previewUrl: string) =>
      req<PreviewSettings>('/api/v1/settings/preview', {
        method: 'PUT',
        body: { previewUrl },
        headers: { 'Content-Type': 'application/json' },
      }),
    previewToken: (type: string, slug: string) =>
      req<{ token: string; expiresInSeconds: number }>('/api/v1/preview-token', {
        method: 'POST',
        body: { type, slug },
        headers: { 'Content-Type': 'application/json' },
      }),
    // Delivery envelope of an UNSAVED body — what the preview iframe renders.
    previewEnvelope: (input: { type: string; slug: string; title: string; locale?: string; body: Record<string, unknown> }) =>
      req<Record<string, unknown>>('/api/v1/preview/envelope', {
        method: 'POST',
        body: input,
        headers: { 'Content-Type': 'application/json' },
      }),
    // Webhook targets (admin only).
    listWebhooks: () => req<WebhookList>('/api/v1/webhooks'),
    createWebhook: (input: Record<string, unknown>) =>
      req<WebhookTarget>('/api/v1/webhooks', {
        method: 'POST',
        body: input,
        headers: { 'Content-Type': 'application/json' },
      }),
    updateWebhook: (id: string, input: Record<string, unknown>) =>
      req<WebhookTarget>(`/api/v1/webhooks/${id}`, {
        method: 'PUT',
        body: input,
        headers: { 'Content-Type': 'application/json' },
      }),
    deleteWebhook: (id: string) => req(`/api/v1/webhooks/${id}`, { method: 'DELETE' }),
    testWebhook: (id: string) => req<WebhookDelivery>(`/api/v1/webhooks/${id}/test`, { method: 'POST' }),
    listWebhookDeliveries: (id: string) =>
      req<{ deliveries: WebhookDelivery[] }>(`/api/v1/webhooks/${id}/deliveries?limit=50`).then((r) => r.deliveries),
    // People in this space and their roles (admin only: the list is personal data).
    listUsers: () => req<{ users: SpaceUser[] }>('/api/v1/users').then((r) => r.users),
    setUserRole: (id: string, role: string) =>
      req<SpaceUser>(`/api/v1/users/${id}/role`, {
        method: 'PUT',
        body: { role },
        headers: { 'Content-Type': 'application/json' },
      }),
    // Access tokens for build jobs and agents (admin only). The key itself comes
    // back once, from create, and is never stored by the server.
    listApiKeys: () => req<{ apiKeys: ApiKey[] }>('/api/v1/api-keys').then((r) => r.apiKeys),
    createApiKey: (input: { name: string; role: string; expiresAt?: string }) =>
      req<ApiKey & { key: string }>('/api/v1/api-keys', {
        method: 'POST',
        body: input,
        headers: { 'Content-Type': 'application/json' },
      }),
    revokeApiKey: (id: string) => req<ApiKey>(`/api/v1/api-keys/${id}`, { method: 'DELETE' }),
    // Invitations (admin only): an address and a role, redeemed at first login.
    listInvitations: () =>
      req<{ invitations: Invitation[] }>('/api/v1/invitations').then((r) => r.invitations),
    createInvitation: (input: { email: string; role: string; expiresInDays?: number }) =>
      req<Invitation>('/api/v1/invitations', {
        method: 'POST',
        body: input,
        headers: { 'Content-Type': 'application/json' },
      }),
    revokeInvitation: (id: string) => req<Invitation>(`/api/v1/invitations/${id}`, { method: 'DELETE' }),
    getSettings: () =>
      req<{ enabledTypes: string[]; allTypes: string[] }>('/api/v1/settings'),
    putSettings: (enabledTypes: string[]) =>
      req<{ enabledTypes: string[]; allTypes: string[] }>('/api/v1/settings', {
        method: 'PUT',
        body: { enabledTypes },
        headers: { 'Content-Type': 'application/json' },
      }),
  }
}
