// useResonans — the typed client for the Resotone backend (/api/v1). The Studio
// is schema-driven: it fetches the registry and renders nav + forms from it, so
// there are no hardcoded content types here.

import type { ActivityPage, ActivityQuery } from '~/utils/activity/entries'
import type { ActivitySummary, PagesShown } from '~/utils/activity/project'
import type { Usage, UsagePeriod } from '~/utils/activity/usage'
import type { DeliveryAccess } from '~/utils/apiKeys'
import type { ExamplePage, GettingStarted, StepId } from '~/utils/gettingStarted'
import type { Problem } from '~/utils/components'
import type { SiteBuild, WebhookDelivery, WebhookList, WebhookStatus, WebhookTarget, WebhookWithSecret } from '~/utils/webhooks'
import type {
  Comment, DocumentVersion, DraftInput, EditorDocument, HistoryEntry, Member, Mention, PageFolder, Schedule, TreeItem, Waiting,
} from '~/utils/editor/types'
import type { PreviewAddress } from '~/utils/editor/previewAddress'
import { listQuery } from '~/utils/media'
import { ownZone } from '~/utils/zonedTime'
import { isSecondStepRefusal, useSecondStep } from '~/composables/useSecondStep'
import { traceHeaders } from '~/utils/traceContext'
import type { AssetPatch, ListQuery, MediaAsset, MediaFolder, MediaPage, MediaRules, MediaUse } from '~/utils/media'

/** One export, as the Admin who asked for it sees it. */
export interface ExportState {
  id: string
  state: 'queued' | 'running' | 'done' | 'failed' | 'expired'
  percent: number
  createdAt: string
  finishedAt?: string
  sizeBytes?: number
  expiresAt?: string
  errorCode?: string
}
export interface ProjectExport {
  /** False where the storage cannot keep an archive private. */
  available: boolean
  /** One runs in the project, this person's or another Admin's. */
  running: boolean
  export: ExportState | null
}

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
  | 'link'
  | 'component'
  | 'navigation'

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
  /** enum: what editors see instead of a value, by value and language */
  optionNames?: Record<string, Record<string, string>>
  /** enum: the project list its values come from, instead of options */
  list?: string
  schemes?: string[]
  hosts?: string[]
  pattern?: string
  format?: string
  /** What editors see; the name when empty. */
  label?: string
  /** Shown under the field. */
  help?: string
  /** Filled in on new documents. */
  default?: unknown

  // What the type needs (US-R221 to US-R237); the API checks them when a
  // component is saved and applies them when a document is published.
  minLength?: number
  maxLength?: number
  min?: number
  max?: number
  integer?: boolean
  includeTime?: boolean
  earliest?: string
  latest?: string
  formatting?: string[]
  assetKinds?: string[]
  requireAlt?: boolean
  /** asset: a gallery; enum: several choices */
  multiple?: boolean
  display?: 'dropdown' | 'radio' | 'checkboxes'
  minItems?: number
  maxItems?: number
  component?: string
  refs?: string[]
  linkKinds?: string[]
  newTab?: boolean
  sites?: string[]

  // How the field sits in the editor (US-R238 to US-R241).
  /** The tab it is under; empty is Content. */
  group?: string
  width?: 'full' | 'half'
  useAsTitle?: boolean
  /** Shown only when this other field is filled in. */
  showWhen?: string
}

// GET /api/v1/me: who is signed in, their organisations and the projects they
// can open in each.
/** A project that is being copied from another: nothing in it can be used yet. */
export interface ProjectCopying {
  from: string
  percent: number
}
export interface MeProject {
  id: string
  name: string
  slug: string
  role: string
  via: 'direct' | 'organisation'
  needsSecondStep?: boolean
  copying?: ProjectCopying
}
export interface MeOrganisation {
  id: string
  name: string
  slug: string
  role: string
  status: string
  /** The role asks for a second sign-in step this sign-in lacks (US-R015). */
  needsSecondStep?: boolean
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
  /** The mail with that link could not be delivered. */
  pendingEmailFailed?: boolean
  /** The second sign-in step of a Resotone account (US-R016). */
  app?: AppState
}

export interface AppState {
  /** This installation has codes from an app. */
  available: boolean
  setUp: boolean
  since?: string
  recoveryCodesLeft: number
  /** From when an app can be set up, after a password reset or a new address. */
  waitUntil?: string
}

/** What a change of the second step asks for again. */
export interface Reauth {
  currentPassword: string
  /** Needed when an app is set up. */
  code?: string
}

/** An app being set up: the only time its secret is told. */
export interface AppEnrolment {
  secret: string
  uri: string
  /** A picture of uri, as a data: address. */
  qr: string
  expiresAt: string
}

/** A change to one's own account. The current password is always required. */
export interface AccountChange {
  name?: string
  email?: string
  currentPassword: string
  newPassword?: string
  signOutOthers: boolean
}

/** A role in one project, as an invitation carries it. */
export interface ProjectGrant {
  projectId: string
  projectName?: string
  role: string
  /** The project was deleted or moved since: the invitation gives nothing there. */
  gone?: boolean
}

/** What accepting an invitation gave. `skipped` are projects that were gone. */
export interface Acceptance {
  orgId: string
  orgRole: string
  granted: ProjectGrant[]
  skipped: ProjectGrant[]
}

/** An invitation to an organisation, with roles in its projects. */
export interface OrgInvitation {
  id: string
  orgId: string
  orgName?: string
  email: string
  orgRole: string
  status: 'pending' | 'accepted' | 'revoked' | 'declined' | 'expired'
  grants: ProjectGrant[]
  createdAt: string
  expiresAt: string
  /** Its mail could not be delivered. */
  mailFailed?: boolean
}
export interface NewInvitation {
  email: string
  orgRole: string
  grants: { projectId: string; role: string }[]
  expiresInDays?: number
  /** An open invitation to the same address, withdrawn when this one is made. */
  replaces?: string
}
/** A new invitation. `link` is there when no mail was sent: the inviter
 *  passes it on. */
export interface SentInvitation extends OrgInvitation {
  mailed: boolean
  link?: string
}

export interface Me {
  /** language is the interface language they chose; absent while they follow
   *  the installation's. */
  person: { id: string; displayName: string; email?: string; language?: string }
  orgs: MeOrganisation[]
  /** Open invitations to the person, to accept or decline. */
  invitations: OrgInvitation[]
  /** Whether this sign-in used a second step, where the installation asks for
   *  one (US-R015); absent where it does not. */
  secondStep?: 'used' | 'missing'
  /** What this request accepted: a first sign-in joins what waited for it. */
  accepted?: Acceptance[]
  truncated?: boolean
}

/** A member of an organisation, as GET /api/v1/organisations/{id}/members lists it. */
export interface OrgMember {
  personId: string
  displayName: string
  email?: string
  role: string
  status: string
  source: string
  lastLoginAt?: string
  projects: { projectId: string; name: string; role: string }[]
}

/** An organisation's members: an admin gets the list, a member the count. */
export interface OrgMemberList {
  memberCount: number
  members?: OrgMember[]
}

export interface ApiKey {
  id: string
  name: string
  /** What a key for scripts and agents may do; a delivery key has an access. */
  role?: string
  /** What a read-only key for the delivery API reads. */
  access?: DeliveryAccess
  /** A delivery key's prefix and last four characters. */
  masked?: string
  createdAt: string
  lastUsedAt?: string
  expiresAt?: string
  revokedAt?: string
  /** Who made it; nobody for a key made on the command line. */
  creatorName?: string
  /** Who made it is no longer in the project's organisation. */
  creatorFormerMember?: boolean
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

/** What is asked of the page tree; what is left out narrows nothing. */
export interface TreeQuery {
  /** Text in the title or the address. */
  q?: string
  type?: string | string[]
  ids?: string[]
  /** Tags a document must have, all of them. */
  tags?: string[]
  /** Only pages with unpublished changes, or with a planned publish. */
  status?: PagesShown
  limit?: number
  /** With the documents of global components, which a reference can point to. */
  globals?: boolean
  /** With how many rules each breaks. */
  problems?: boolean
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
  version: number
  tags: string[]
  // Absent for a live document; set while it is in the bin.
  deletedAt?: string
}

/** The addresses the site can be shown from, the first one first (US-R311). */
export interface PreviewAddresses {
  // `origin` is the ONLY one Studio exchanges postMessages with ("" = not usable).
  addresses: (PreviewAddress & { origin: string })[]
  // Whether the server can sign preview tokens; without them no address works.
  tokensReady: boolean
}

export interface CreateInput {
  type: string
  /** None for a new page: the server makes it from the title. */
  slug?: string
  /** The folder of a new page; none or null is the top level. */
  folderId?: string | null
  title: string
  body?: Record<string, unknown>
}

import type { InstallationInfo } from '~/utils/shell'

/** What a new project is made from (US-R043). */
export interface NewProject {
  name: string
  siteUrl?: string
  locales?: string[]
  /** The project whose components it gets a copy of. */
  componentsFrom?: string
}

/** The page a project opens on: the chosen one, else the page with the slug
 *  home. `documentId` is the choice, also while that page is in the bin. */
export interface ProjectLanguages {
  locales: string[]
  /** One of them: what a required field is filled in in. */
  defaultLocale: string
  /** Whether a missing translation gives the default language's text. */
  fallback: boolean
}
/** `chosen` is false while they are only what the installation gives. */
export type ReadLanguages = ProjectLanguages & { chosen: boolean }

export interface DocumentSettings {
  /** The type of a document made without choosing one; '' for none. */
  defaultType: string
  /** Whether a new slug may hold letters outside a-z. */
  specialSlugs: boolean
}

export interface HomePage {
  documentId: string | null
  source: 'setting' | 'slug' | 'none'
  document: { id: string; type: string; title: string; slug: string } | null
}

export function useResonans() {
  const cfg = useRuntimeConfig()
  const base = (cfg.public.apiBase as string) || ''
  const devTenant = (cfg.public.devTenant as string) || ''
  const { activeId, projectId } = useSpaces()
  const auth = useAuth()

  /** The headers of a call; `project` is for one that is not the open project. */
  function headers(extra: Record<string, string> = {}, project = ''): Record<string, string> {
    const h: Record<string, string> = { ...extra }
    // 🔴 THE TWO WAYS IN ARE MUTUALLY EXCLUSIVE, AND THE SERVER AGREES.
    // Logged in (OIDC), every call goes through the editor's own server at
    // /proxy, which adds the bearer token there — this page never holds one,
    // and the proxy forwards no tenant header. With no OIDC configured we are
    // in dev mode and the tenant header is the only way in.
    if (auth.enabled.value) {
      // The one header that picks a project; the server checks the role in it.
      const id = project || projectId.value
      if (id) h['X-Resotone-Project'] = id
      return h
    }
    // Tenant = the ACTIVE SPACE (space ≡ tenant), falling back to
    // the configured dev-tenant. Dev-mode only: in prod the session/JWT supplies
    // the tenant and this header is ignored server-side.
    const tenant = project || activeId.value || devTenant
    if (tenant) h['X-Dev-Tenant'] = tenant
    return h
  }

  // No explicit `Promise<T>` return type: $fetch resolves to
  // TypedInternalResponse<…, T, "get">, which is T for these plain URLs but is
  // not assignable to Promise<T> by name. Inferring keeps the callers' types
  // without casting away the difference.
  async function req<T>(path: string, { project, ...opts }: Record<string, unknown> & { project?: string } = {}) {
    // `headers` goes LAST: spread after `...opts`, a caller's own headers
    // (e.g. Content-Type) replaced the merged set and dropped the tenant header,
    // so every write with a body got 403 while every read worked.
    const url = `${auth.enabled.value ? '/proxy' : base}${path}`
    try {
      return await $fetch<T>(url, {
        credentials: 'include',
        ...opts,
        headers: { ...headers(opts.headers as Record<string, string>, project), ...traceHeaders(url) },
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
        // Signed out here only once the page is left: with unsaved changes the
        // person may stay, and what they typed is in the project still open.
        const stayed = await navigateTo({ path: '/login', query: { next: globalThis.location.pathname + globalThis.location.search } })
        if (!stayed) {
          auth.user.value = null
          await useWorkspace().loadMe()
        }
      }
      // A project the person no longer has answers 404 to everything.
      if (status === 404) void useWorkspace().leaveIfGone()
      if (isSecondStepRefusal(e)) useSecondStep().refused()
      throw e
    }
  }

  const json = { 'Content-Type': 'application/json' }
  const doc = (id: string, rest = '') => `/api/v1/documents/${encodeURIComponent(id)}${rest}`

  function readTree<T>(f: TreeQuery) {
    const q = new URLSearchParams()
    if (f.q) q.set('q', f.q)
    for (const type of [f.type ?? []].flat()) if (type) q.append('type', type)
    for (const id of f.ids ?? []) q.append('id', id)
    for (const tag of f.tags ?? []) q.append('tag', tag)
    if (f.status) q.set('status', f.status)
    if (f.limit) q.set('limit', String(f.limit))
    if (f.globals) q.set('globals', 'true')
    if (f.problems) q.set('problems', 'true')
    const qs = q.toString()
    return req<T>(`/api/v1/documents/tree${qs ? `?${qs}` : ''}`)
  }

  // The editor (M6): drafts that do not go live, publishing, history,
  // schedules, the page tree and comments.
  const editor = {
    tree: (f: TreeQuery = {}) => readTree<{ documents: TreeItem[] }>(f).then((r) => r.documents),
    /** The first documents a search finds, and how many there are in all. */
    findDocuments: (f: TreeQuery & { limit: number }) => readTree<{ documents: TreeItem[]; total: number }>(f),
    folders: () => req<{ folders: PageFolder[] }>('/api/v1/document-folders').then((r) => r.folders),
    createFolder: (name: string, parentId: string | null) =>
      req<PageFolder>('/api/v1/document-folders', { method: 'POST', body: { name, parentId }, headers: json }),
    renameFolder: (id: string, name: string) =>
      req<PageFolder>(`/api/v1/document-folders/${id}`, { method: 'PATCH', body: { name }, headers: json }),
    deleteFolder: (id: string) => req<void>(`/api/v1/document-folders/${id}`, { method: 'DELETE' }),
    draft: (id: string) => req<EditorDocument>(doc(id, '/draft')),
    saveDraft: (id: string, input: DraftInput) =>
      req<EditorDocument>(doc(id, '/draft'), { method: 'PUT', body: input, headers: json }),
    publish: (id: string, baseVersion?: number) =>
      req<{ document: EditorDocument; alreadyPublished: boolean }>(doc(id, '/publish'), {
        method: 'POST', body: { baseVersion }, headers: json,
      }),
    unpublish: (id: string, baseVersion?: number) =>
      req<EditorDocument>(doc(id, '/unpublish'), { method: 'POST', body: { baseVersion }, headers: json }),
    discard: (id: string, baseVersion?: number) =>
      req<EditorDocument>(doc(id, '/discard'), { method: 'POST', body: { baseVersion }, headers: json }),
    /** A new draft with this title, the same content and the same tags. */
    duplicate: (id: string, title: string) =>
      req<Document>(doc(id, '/duplicate'), { method: 'POST', body: { title }, headers: json }),
    /** A new title in the draft; the address stays. */
    rename: (id: string, title: string, baseVersion?: number) =>
      req<EditorDocument>(doc(id, '/rename'), { method: 'POST', body: { title, baseVersion }, headers: json }),
    /** Tags are not part of the draft: they are live at once. */
    setTags: (id: string, tags: string[], ifVersion: number) =>
      req<Document>(doc(id), { method: 'PATCH', body: { tags, ifVersion }, headers: json }),
    history: (id: string, before?: number, limit = 30) =>
      req<{ versions: HistoryEntry[] }>(doc(id, `/versions?limit=${limit}${before ? `&before=${before}` : ''}`)).then(
        (r) => r.versions,
      ),
    /** One version with its content. */
    version: (id: string, version: number) => req<DocumentVersion>(doc(id, `/versions/${version}`)),
    restore: (id: string, version: number, baseVersion?: number) =>
      req<EditorDocument>(doc(id, `/versions/${version}/restore`), { method: 'POST', body: { timeZone: ownZone(), baseVersion }, headers: json }),
    json: (id: string, state: 'draft' | 'published', locale: string) =>
      req<Record<string, unknown>>(doc(id, `/json?state=${state}&locale=${encodeURIComponent(locale)}`)),
    schedule: (id: string, publishAt: string) =>
      req<Schedule>(doc(id, '/schedule'), { method: 'POST', body: { publishAt }, headers: json }),
    cancelSchedule: (id: string) => req(doc(id, '/schedule'), { method: 'DELETE' }),
    // The review of a page (US-R164, US-R165); an answer names the revision that was read.
    sendForReview: (id: string, input: { asked?: string; message: string; baseVersion?: number }) =>
      req<EditorDocument>(doc(id, '/review'), { method: 'POST', body: input, headers: json }),
    approve: (id: string, revision: number) =>
      req<EditorDocument>(doc(id, '/review/approve'), { method: 'POST', body: { revision }, headers: json }),
    sendBack: (id: string, revision: number, message: string) =>
      req<EditorDocument>(doc(id, '/review/send-back'), { method: 'POST', body: { revision, message }, headers: json }),
    /** Everyone else who can approve a page. */
    reviewers: () => req<{ members: Member[] }>('/api/v1/members?review=true').then((r) => r.members),
    comments: (id: string) => req<{ comments: Comment[] }>(doc(id, '/comments')).then((r) => r.comments),
    comment: (id: string, input: { componentKey: string; text: string; mentions: string[] }) =>
      req<Comment>(doc(id, '/comments'), { method: 'POST', body: input, headers: json }),
    reply: (commentId: string, input: { text: string; mentions: string[] }) =>
      req<Comment>(`/api/v1/comments/${encodeURIComponent(commentId)}/replies`, { method: 'POST', body: input, headers: json }),
    setResolved: (commentId: string, resolved: boolean) =>
      req<Comment>(`/api/v1/comments/${encodeURIComponent(commentId)}/${resolved ? 'resolve' : 'reopen'}`, { method: 'POST' }),
    editComment: (commentId: string, input: { text: string; mentions: string[] }) =>
      req<Comment>(`/api/v1/comments/${encodeURIComponent(commentId)}`, { method: 'PATCH', body: input, headers: json }),
    deleteComment: (commentId: string) => req(`/api/v1/comments/${encodeURIComponent(commentId)}`, { method: 'DELETE' }),
    mentions: () => req<{ comments: Mention[] }>('/api/v1/comments/mentions').then((r) => r.comments),
    waiting: () => req<Waiting>('/api/v1/activity/waiting'),
    activity: (query: ActivityQuery & { scope: 'everyone' | 'mine' }) => req<ActivityPage>('/api/v1/activity', { query }),
    /** Every row the filters keep, as a file. */
    exportActivity: (query: ActivityQuery & { scope: 'everyone' | 'mine' }) => req<Blob>('/api/v1/activity.csv', { query, responseType: 'blob' }),
    usage: (period: UsagePeriod) => req<Usage>('/api/v1/usage', { query: { period } }),
    exportUsage: (period: UsagePeriod) => req<Blob>('/api/v1/usage.csv', { query: { period }, responseType: 'blob' }),
    activitySummary: () => req<ActivitySummary>('/api/v1/activity/summary'),
    members: () => req<{ members: Member[] }>('/api/v1/members').then((r) => r.members),
  }

  // An upload with progress. $fetch reports none, so this one request goes
  // through XMLHttpRequest, with the same prefix and headers as req. A failure
  // carries the server's JSON body as `data`, as $fetch's errors do.
  function upload<T>(
    method: 'POST' | 'PUT',
    path: string,
    file: File,
    fields: Record<string, string>,
    onProgress?: (fraction: number) => void,
  ): Promise<T> {
    const prefix = auth.enabled.value ? '/proxy' : base
    const fd = new FormData()
    fd.append('file', file)
    for (const [name, value] of Object.entries(fields)) fd.append(name, value)
    return new Promise<T>((resolve, reject) => {
      const xhr = new XMLHttpRequest()
      const url = `${prefix}${path}`
      xhr.open(method, url)
      xhr.withCredentials = true
      for (const [k, v] of Object.entries({ ...headers(), ...traceHeaders(url) })) xhr.setRequestHeader(k, v)
      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable && onProgress) onProgress(e.loaded / e.total)
      }
      xhr.onload = () => {
        let data: unknown = null
        try {
          data = JSON.parse(xhr.responseText)
        } catch {
          // not JSON: data stays null
        }
        if (xhr.status >= 200 && xhr.status < 300) resolve(data as T)
        else {
          const failed = Object.assign(new Error(`upload failed (${xhr.status})`), { status: xhr.status, data })
          if (isSecondStepRefusal(failed)) useSecondStep().refused()
          reject(failed)
        }
      }
      xhr.onerror = () => reject(new Error('upload failed: no connection'))
      xhr.send(fd)
    })
  }

  return {
    editor,
    // The bare call, for clients of one area (useLists, useTags) that build
    // their own methods on it rather than growing this list further.
    request: req,
    me: () => req<Me>('/api/v1/me'),
    /** The person's interface language; null follows the installation's. */
    setLanguage: (language: string | null) =>
      req<void>('/api/v1/me', { method: 'PATCH', body: { language }, headers: { 'Content-Type': 'application/json' } }),
    // The installation's name, version, Help links and support address.
    installation: () => req<InstallationInfo>('/api/v1/installation'),
    // Organisations and projects (US-R021, US-R043).
    createOrganisation: (name: string, slug?: string) =>
      req<{ id: string; name: string }>('/api/v1/organisations', { method: 'POST', body: { name, slug }, headers: { 'Content-Type': 'application/json' } }),
    createProject: (orgId: string, input: NewProject) =>
      req<{ id: string; name: string; orgId: string }>(`/api/v1/organisations/${encodeURIComponent(orgId)}/projects`, {
        method: 'POST',
        body: input,
        headers: { 'Content-Type': 'application/json' },
      }),
    // The organisation's invitations, newest first (US-R035, US-R036).
    listInvitations: (orgId: string) =>
      req<{ invitations: OrgInvitation[] }>(`/api/v1/organisations/${encodeURIComponent(orgId)}/invitations`).then((r) => r.invitations),
    createInvitation: (orgId: string, input: NewInvitation) =>
      req<SentInvitation>(`/api/v1/organisations/${encodeURIComponent(orgId)}/invitations`, {
        method: 'POST',
        body: input,
        headers: { 'Content-Type': 'application/json' },
      }),
    revokeInvitation: (orgId: string, id: string) =>
      req<OrgInvitation>(`/api/v1/organisations/${encodeURIComponent(orgId)}/invitations/${encodeURIComponent(id)}`, { method: 'DELETE' }),
    // The person's own pending invitations (US-R037, US-R009).
    acceptPending: (id: string) => req<Acceptance>(`/api/v1/me/invitations/${encodeURIComponent(id)}/accept`, { method: 'POST' }),
    declinePending: (id: string) => req<unknown>(`/api/v1/me/invitations/${encodeURIComponent(id)}/decline`, { method: 'POST' }),
    // The signed-in person's own Resotone account (US-R010, US-R011).
    myAccount: () => req<Account>('/api/v1/me/account'),
    changeAccount: (change: AccountChange) => req<Account>('/api/v1/me/account', { method: 'PATCH', body: change }),
    // Its second sign-in step (US-R016).
    startApp: (body: Reauth) => req<AppEnrolment>('/api/v1/me/account/app', { method: 'POST', body }),
    confirmApp: (code: string) =>
      req<{ recoveryCodes: string[] }>('/api/v1/me/account/app/confirm', { method: 'POST', body: { code } }).then((r) => r.recoveryCodes),
    removeApp: (body: Reauth) => req<unknown>('/api/v1/me/account/app/remove', { method: 'POST', body }),
    newRecoveryCodes: (body: Reauth) =>
      req<{ recoveryCodes: string[] }>('/api/v1/me/account/recovery-codes', { method: 'POST', body }).then((r) => r.recoveryCodes),
    confirmStep: (code: string) => req<unknown>('/api/v1/me/account/second-step', { method: 'POST', body: { code } }),
    // Accepts an invitation by its link, as the signed-in person.
    acceptInvitation: (token: string) =>
      req<Acceptance>(`/api/v1/invitation-links/${encodeURIComponent(token)}/accept`, { method: 'POST' }),
    schema: () => req<Schema>('/api/v1/schema'),
    // The bin is a separate axis from status, so it is a separate argument:
    // folding it into `status` would make "published" and "deleted" look like
    // alternatives when a deleted document keeps the status it had.
    deleteDocument: (id: string) => req<Document>(`/api/v1/documents/${id}`, { method: 'DELETE' }),
    /** Out of the bin, as a draft; at `slug` when another page has its own. */
    restoreDocument: (id: string, slug?: string) =>
      req<Document>(doc(id, '/restore'), { method: 'POST', body: slug ? { slug } : {}, headers: json }),
    /** Deletes a document in the bin for good. */
    purgeDocument: (id: string) => req<unknown>(doc(id, '/permanent'), { method: 'DELETE' }),
    listDeletedDocuments: () =>
      req<{ documents: Document[] }>('/api/v1/documents?deleted=only').then((r) => r.documents),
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
    // What keeps a draft from being published: the rules of its component it
    // breaks (US-R209). Saving is never blocked by them.
    documentProblems: (id: string) =>
      req<{ problems: Problem[] }>(`/api/v1/documents/${id}/problems`).then((r) => r.problems),
    /** The rules a body that is not saved breaks; an empty field breaks none. */
    bodyProblems: (type: string, body: Record<string, unknown>) =>
      req<{ problems: Problem[] }>('/api/v1/problems', { method: 'POST', body: { type, body }, headers: json }).then((r) => r.problems),
    // The media library (docs/api/openapi.yaml, /api/v1/assets and /api/v1/asset-folders).
    listAssets: (q: ListQuery = {}) => req<MediaPage>(`/api/v1/assets${listQuery(q)}`),
    getAsset: (id: string) => req<MediaAsset>(`/api/v1/assets/${id}`),
    /** `keepDuplicate` stores a file the library has already; without it the
     *  server refuses, and answers with the one it has (US-R273). */
    uploadAsset: (file: File, folder?: string | null, onProgress?: (fraction: number) => void, keepDuplicate = false) =>
      upload<MediaAsset>('POST', '/api/v1/assets', file, { ...(folder ? { folder } : {}), duplicate: keepDuplicate ? 'keep' : 'refuse' }, onProgress),
    replaceAsset: (id: string, file: File, onProgress?: (fraction: number) => void) =>
      upload<MediaAsset>('PUT', `/api/v1/assets/${id}/content`, file, {}, onProgress),
    patchAsset: (id: string, patch: AssetPatch) =>
      req<MediaAsset>(`/api/v1/assets/${id}`, {
        method: 'PATCH',
        body: patch,
        headers: { 'Content-Type': 'application/json' },
      }),
    assetUsage: (id: string) => req<{ uses: MediaUse[] }>(`/api/v1/assets/${id}/usage`).then((r) => r.uses),
    deleteAsset: (id: string) => req<MediaAsset>(`/api/v1/assets/${id}`, { method: 'DELETE' }),
    restoreAsset: (id: string) => req<MediaAsset>(`/api/v1/assets/${id}/restore`, { method: 'POST' }),
    // Removes a file in the bin for good, its stored bytes included. Admin only.
    purgeAsset: (id: string) => req<void>(`/api/v1/assets/${id}/permanent`, { method: 'DELETE' }),
    // An image's small picture, for a file in the bin too. Null when the API
    // sends the person to the picture's public address instead: that redirect
    // is not followed, since a CDN need not let this page read its answer.
    assetPreview: (id: string, signal?: AbortSignal) =>
      req<Blob | undefined>(`/api/v1/assets/${id}/preview`, { responseType: 'blob', redirect: 'manual', retry: 0, signal }).then((b) => b ?? null),
    // The original's address for a download link; the route answers with the
    // file as an attachment (or a redirect to the CDN).
    assetDownloadUrl: (id: string) => `${auth.enabled.value ? '/proxy' : base}/api/v1/assets/${id}/original`,
    listFolders: () => req<{ folders: MediaFolder[] }>('/api/v1/asset-folders').then((r) => r.folders),
    createFolder: (name: string) =>
      req<MediaFolder>('/api/v1/asset-folders', {
        method: 'POST',
        body: { name },
        headers: { 'Content-Type': 'application/json' },
      }),
    renameFolder: (id: string, name: string) =>
      req<MediaFolder>(`/api/v1/asset-folders/${id}`, {
        method: 'PATCH',
        body: { name },
        headers: { 'Content-Type': 'application/json' },
      }),
    deleteFolder: (id: string) => req<void>(`/api/v1/asset-folders/${id}`, { method: 'DELETE' }),
    /** The home page of the open project, or of another one before it opens:
     *  then it must not keep the person waiting. */
    homePage: (project?: string) => req<HomePage>('/api/v1/settings/home', project ? { project, timeout: 5000 } : {}),
    setHomePage: (documentId: string | null) => req<HomePage>('/api/v1/settings/home', { method: 'PUT', body: { documentId }, headers: json }),
    /** How far the project is with Getting started, as this person sees it. */
    gettingStarted: () => req<GettingStarted>('/api/v1/getting-started'),
    /** Changes what it names and leaves the rest. */
    updateGettingStarted: (change: { done?: Partial<Record<StepId, boolean>>; source?: string; framework?: string }) =>
      req<GettingStarted>('/api/v1/getting-started', { method: 'PATCH', body: change, headers: json }),
    dismissGettingStarted: (dismissed: boolean) => req<void>('/api/v1/getting-started/dismissed', { method: 'PUT', body: { dismissed }, headers: json }),
    /** The page the examples of the API fetch. */
    examplePage: () => req<ExamplePage>('/api/v1/example-page'),
    languages: () => req<ReadLanguages>('/api/v1/settings/languages'),
    setLanguages: (languages: ProjectLanguages) =>
      req<ReadLanguages>('/api/v1/settings/languages', { method: 'PUT', body: languages, headers: json }),
    /** How the project's documents are made (US-R310). */
    documentSettings: () => req<DocumentSettings>('/api/v1/settings/documents'),
    setDocumentSettings: (settings: DocumentSettings) =>
      req<DocumentSettings>('/api/v1/settings/documents', { method: 'PUT', body: settings, headers: json }),
    /** The project's rules for files, and the most the installation allows. */
    mediaRules: () => req<MediaRules & { limit: MediaRules }>('/api/v1/settings/media'),
    setMediaRules: (rules: MediaRules) =>
      req<MediaRules & { limit: MediaRules }>('/api/v1/settings/media', { method: 'PUT', body: rules, headers: json }),
    /** The project's time zone, an IANA name; '' for none. */
    timeZone: () => req<{ timeZone: string }>('/api/v1/settings/time-zone').then((r) => r.timeZone),
    setTimeZone: (timeZone: string) =>
      req<{ timeZone: string }>('/api/v1/settings/time-zone', { method: 'PUT', body: { timeZone }, headers: json }).then((r) => r.timeZone),
    /** Whether pages must be approved before they are published (US-R166). */
    approvalRequired: () => req<{ required: boolean }>('/api/v1/settings/approval').then((r) => r.required),
    setApprovalRequired: (required: boolean) =>
      req<{ required: boolean }>('/api/v1/settings/approval', { method: 'PUT', body: { required }, headers: json }).then((r) => r.required),
    previewAddresses: () => req<PreviewAddresses>('/api/v1/settings/preview-addresses'),
    setPreviewAddresses: (addresses: PreviewAddress[]) =>
      req<PreviewAddresses>('/api/v1/settings/preview-addresses', { method: 'PUT', body: { addresses }, headers: json }),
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
    // Webhook targets (developer and up).
    listWebhooks: () => req<WebhookList>('/api/v1/webhooks'),
    createWebhook: (input: Record<string, unknown>) =>
      req<WebhookWithSecret>('/api/v1/webhooks', {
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
    // --- export of the project (US-R318): the caller's own, and whether one runs ---
    getExport: () => req<ProjectExport>('/api/v1/exports'),
    startExport: () => req<ExportState>('/api/v1/exports', { method: 'POST' }),
    // The browser follows this itself, so the project is in the address: the
    // proxy makes it the header, and the server checks the person each time.
    exportDownloadUrl: (id: string) => `/proxy/api/v1/exports/${id}/download?project=${projectId.value}`,
    testWebhook: (id: string) => req<WebhookDelivery>(`/api/v1/webhooks/${id}/test`, { method: 'POST' }),
    runWebhook: (id: string) => req<unknown>(`/api/v1/webhooks/${id}/run`, { method: 'POST' }),
    retryWebhook: (id: string) => req<WebhookDelivery>(`/api/v1/webhooks/${id}/retry`, { method: 'POST' }),
    /** What a Publisher is told of the webhooks. */
    webhookStatus: () => req<{ webhooks: WebhookStatus[] }>('/api/v1/webhook-status').then((r) => r.webhooks),
    /** A new signing secret; the old one signs nothing more. */
    renewWebhookSecret: (id: string) => req<WebhookWithSecret>(`/api/v1/webhooks/${id}/secret`, { method: 'POST' }),
    /** Which changes start a build of the site, for whoever publishes. */
    siteBuilds: () => req<{ builds: SiteBuild[] }>('/api/v1/site-builds').then((r) => r.builds),
    listWebhookDeliveries: (id: string) =>
      req<{ deliveries: WebhookDelivery[] }>(`/api/v1/webhooks/${id}/deliveries?limit=50`).then((r) => r.deliveries),
    // API keys (developer and up): with an access for the delivery API, with a
    // role for scripts and agents. The key itself comes back once, from create,
    // and is never stored by the server.
    listApiKeys: () => req<{ apiKeys: ApiKey[] }>('/api/v1/api-keys').then((r) => r.apiKeys),
    createApiKey: (input: { name: string; expiresAt?: string } & ({ role: string } | { access: DeliveryAccess })) =>
      req<ApiKey & { key: string }>('/api/v1/api-keys', {
        method: 'POST',
        body: input,
        headers: { 'Content-Type': 'application/json' },
      }),
    revokeApiKey: (id: string) => req<ApiKey>(`/api/v1/api-keys/${id}`, { method: 'DELETE' }),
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
