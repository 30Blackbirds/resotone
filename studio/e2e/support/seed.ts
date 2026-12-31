// Arranges what a scenario's "Given" needs straight through the API, the way
// a person would through the screens, only faster: accounts, organisations,
// projects and invitations. What the scenario is about is always done in the
// browser; this only sets the stage.
import { band, organisation } from '../../test/fake'
import { appCode } from './appCode'
import { editorLink, SUBJECTS, waitForMails } from './mail'
import type { Actor } from './people'
import type { Installation } from './stack'

export interface Session {
  token: string
}
export interface Org {
  id: string
  name: string
  slug: string
}
export interface Project {
  id: string
  name: string
  slug: string
}

export interface Asset {
  id: string
  filename: string
}

async function call<T>(inst: Installation, method: string, path: string, body?: unknown, session?: Session, project?: Project): Promise<T> {
  const headers: Record<string, string> = { accept: 'application/json' }
  if (body !== undefined) headers['content-type'] = 'application/json'
  if (session) headers.authorization = `Bearer ${session.token}`
  if (project) headers['X-Resotone-Project'] = project.id
  const res = await fetch(`${inst.api}/api/v1/${path}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  const text = await res.text()
  if (!res.ok) throw new Error(`${method} /api/v1/${path} answered ${res.status}: ${text}`)
  return (text ? JSON.parse(text) : {}) as T
}

/** A slug that no other scenario run uses. */
export const slug = (name: string, tag: string) =>
  `${name
    .normalize('NFKD')
    .replace(/[^\w\s-]/g, '')
    .trim()
    .toLowerCase()
    .replace(/[\s_]+/g, '-')
    .slice(0, 40)}-${tag}`.toLowerCase()

/** A value of a list. */
export interface ListValue {
  value: string
  names: Record<string, string>
}

export const seed = {
  /** Signs up; the account is unconfirmed until its mailed link is used. */
  signUp: (inst: Installation, a: Actor) =>
    call(inst, 'POST', 'auth/accounts', { name: a.name, email: a.email, password: a.password }),

  /** The token from the newest link of a kind mailed to the address. */
  async linkToken(email: string, subject: RegExp, path: string, count = 1): Promise<string> {
    const mails = await waitForMails(email, subject, count)
    return decodeURIComponent(new URL(editorLink(mails[mails.length - 1]!, path)).hash.slice(1))
  },

  /** A confirmed account whose password is the actor's, signed in. */
  async account(inst: Installation, a: Actor): Promise<Session> {
    await seed.signUp(inst, a)
    const token = await seed.linkToken(a.email, SUBJECTS.confirm, '/confirm')
    const confirmed = await call<{ signedIn: Session }>(inst, 'POST', 'auth/confirm', { token, password: a.password })
    return confirmed.signedIn
  },

  /** Sets an app up for the account; the answer is what the person kept. */
  async app(inst: Installation, s: Session, a: Actor): Promise<{ secret: string; recoveryCodes: string[] }> {
    const { secret } = await call<{ secret: string }>(inst, 'POST', 'me/account/app', { currentPassword: a.password }, s)
    const { recoveryCodes } = await call<{ recoveryCodes: string[] }>(inst, 'POST', 'me/account/app/confirm', { code: appCode(secret) }, s)
    return { secret, recoveryCodes }
  },

  signIn: (inst: Installation, a: Actor) => call<Session>(inst, 'POST', 'auth/sign-in', { email: a.email, password: a.password }),

  organisation(inst: Installation, s: Session, index: number, tag: string): Promise<Org> {
    const name = organisation(index).name
    return call<Org>(inst, 'POST', 'organisations', { name, slug: slug(name, tag) }, s)
  },

  project(inst: Installation, s: Session, org: Org, index: number, tag: string): Promise<Project> {
    const name = band(index).name
    return call<Project>(inst, 'POST', `organisations/${org.id}/projects`, { name, slug: slug(name, tag) }, s)
  },

  invite(inst: Installation, s: Session, org: Org, email: string, project: Project, role: string) {
    return call<{ id: string }>(inst, 'POST', `organisations/${org.id}/invitations`, {
      email,
      grants: [{ projectId: project.id, role }],
    }, s)
  },

  withdraw: (inst: Installation, s: Session, org: Org, invitationId: string) =>
    call(inst, 'DELETE', `organisations/${org.id}/invitations/${invitationId}`, undefined, s),

  /** Accepts an invitation from its mailed token, as the signed-in person. */
  accept: (inst: Installation, s: Session, token: string) =>
    call(inst, 'POST', `invitation-links/${encodeURIComponent(token)}/accept`, {}, s),

  /** Declines it from its mailed token, signed in or not. */
  decline: (inst: Installation, token: string) => call(inst, 'POST', `invitation-links/${encodeURIComponent(token)}/decline`),

  /** An account with a role in the project, invited and accepted. */
  async member(inst: Installation, s: Session, org: Org, p: Project, a: Actor, role: string): Promise<Session> {
    const member = await seed.account(inst, a)
    await seed.invite(inst, s, org, a.email, p, role)
    await seed.accept(inst, member, await seed.linkToken(a.email, SUBJECTS.invitation, '/invite'))
    return member
  },

  /** Whether pages of the project must be approved before they are published. */
  requireApproval: (inst: Installation, s: Session, p: Project, required: boolean) =>
    call(inst, 'PUT', 'settings/approval', { required }, s, p),

  forgotPassword: (inst: Installation, email: string) => call(inst, 'POST', 'auth/password/forgot', { email }),

  /** A key of the project for the delivery API; the answer is the key. */
  deliveryKey: async (inst: Installation, s: Session, p: Project, name: string, access: 'published' | 'preview') =>
    (await call<{ key: string }>(inst, 'POST', 'api-keys', { name, access }, s, p)).key,

  /** The token Studio puts in a preview address, for one page and a short time. */
  previewToken: (inst: Installation, s: Session, p: Project, type: string, pageSlug: string) =>
    call<{ token: string }>(inst, 'POST', 'preview-token', { type, slug: pageSlug }, s, p),

  buildHook: (inst: Installation, s: Session, p: Project, name: string, url: string) =>
    call<{ id: string }>(inst, 'POST', 'webhooks', { name, url, enabled: true, events: ['published'], contentTypes: [], bodyMode: 'empty' }, s, p),

  runWebhook: (inst: Installation, s: Session, p: Project, id: string) => call(inst, 'POST', `webhooks/${id}/run`, {}, s, p),

  /** The addresses the editor can show the site from. */
  previewAddresses: (inst: Installation, s: Session, p: Project, addresses: { name: string; url: string }[]) =>
    call(inst, 'PUT', 'settings/preview-addresses', { addresses }, s, p),

  /** A component of the project with its fields, as an administrator makes
   *  one in Components. */
  async component(inst: Installation, s: Session, p: Project, name: string, kind: string, fields: Record<string, unknown>[]) {
    const c = await call<{ id: string }>(inst, 'POST', 'components', { name, kind }, s, p)
    for (const f of fields) await call(inst, 'POST', `components/${c.id}/fields`, f, s, p)
    return c
  },

  /** The organisation's projects the person can open. */
  projects: async (inst: Installation, s: Session, org: Org) =>
    (await call<{ projects: Project[] }>(inst, 'GET', `organisations/${org.id}/projects`, undefined, s)).projects,

  /** What a project holds: the names of its components, its pages and its files. */
  async contents(inst: Installation, s: Session, p: Project) {
    const read = <T>(path: string) => call<T>(inst, 'GET', path, undefined, s, p)
    const [{ components }, { documents }, { assets }] = await Promise.all([
      read<{ components: { name: string }[] }>('components'),
      read<{ documents: { id: string; type: string; title: string; status: string }[] }>('documents'),
      read<{ assets: Asset[] }>('assets'),
    ])
    return { components: components.map((c) => c.name).sort(), documents, assets }
  },

  /** The saved fields of a component. */
  async fields(inst: Installation, s: Session, p: Project, name: string) {
    const { components } = await call<{ components: { name: string; fields: { name: string; options?: string[] }[] }[] }>(inst, 'GET', 'components', undefined, s, p)
    return components.find((c) => c.name === name)?.fields ?? []
  },

  /** A navigation component, as Add navigation makes it. */
  navigation: (inst: Installation, s: Session, p: Project, name: string) =>
    call(inst, 'POST', 'globals', { name, kind: 'navigation' }, s, p),

  /** Saves a global's body as its draft, on top of whatever it has. */
  async globalDraft(inst: Installation, s: Session, p: Project, name: string, body: Record<string, unknown>) {
    const g = await call<{ document: { version: number } }>(inst, 'GET', `globals/${name}`, undefined, s, p)
    return call(inst, 'PUT', `globals/${name}/draft`, { body, baseVersion: g.document.version }, s, p)
  },

  publishGlobal: (inst: Installation, s: Session, p: Project, name: string) =>
    call(inst, 'POST', `globals/${name}/publish`, {}, s, p),

  global: (inst: Installation, s: Session, p: Project, name: string) =>
    call<{ document: { status: string; version: number; body: Record<string, unknown> } }>(inst, 'GET', `globals/${name}`, undefined, s, p),

  /** A page of a content type, published or left a draft. */
  async page(inst: Installation, s: Session, p: Project, type: string, title: string, pageSlug: string, publish: boolean, body: Record<string, unknown> = {}) {
    const d = await call<{ id: string }>(inst, 'POST', 'documents', { type, title, slug: pageSlug, body }, s, p)
    if (publish) await call(inst, 'POST', `documents/${d.id}/publish`, {}, s, p)
    return d
  },

  /** A folder of pages; its address is made from the name. */
  pageFolder: (inst: Installation, s: Session, p: Project, name: string) =>
    call<{ id: string; path: string }>(inst, 'POST', 'document-folders', { name }, s, p),

  /** Puts a page in a folder; a published one keeps its address until the next publish. */
  movePage: (inst: Installation, s: Session, p: Project, id: string, folderId: string) =>
    call(inst, 'PUT', `documents/${id}/draft`, { folderId }, s, p),

  /** Takes away the content types a new project starts with, after the
   *  references that keep them in use. */
  async noContentTypes(inst: Installation, s: Session, p: Project) {
    const { components } = await call<{ components: { id: string; kind: string; fields: { name: string }[] }[] }>(inst, 'GET', 'components', undefined, s, p)
    for (const c of components) {
      for (const f of c.fields.filter((x) => JSON.stringify(x).includes('"ref"'))) await call(inst, 'DELETE', `components/${c.id}/fields/${f.name}`, undefined, s, p)
    }
    for (const c of components.filter((x) => x.kind === 'content_type')) await call(inst, 'DELETE', `components/${c.id}`, undefined, s, p)
  },

  /** Saves what is given as the page's draft, on top of its newest version. */
  async saveDraft(inst: Installation, s: Session, p: Project, id: string, change: { title?: string; body?: Record<string, unknown> }) {
    const { version } = await seed.draft(inst, s, p, id)
    return call(inst, 'PUT', `documents/${id}/draft`, { ...change, baseVersion: version }, s, p)
  },

  /** A page as the editor opens it: its draft and its status. */
  draft: (inst: Installation, s: Session, p: Project, id: string) =>
    call<{ title: string; slug: string; folderId?: string; status: string; version: number; body: Record<string, unknown> }>(inst, 'GET', `documents/${id}/draft`, undefined, s, p),

  /** When a page is planned to be published; it fails when it is not. */
  schedule: (inst: Installation, s: Session, p: Project, id: string) => call<{ publishAt: string }>(inst, 'GET', `documents/${id}/schedule`, undefined, s, p),

  publishPage: (inst: Installation, s: Session, p: Project, id: string) => call(inst, 'POST', `documents/${id}/publish`, {}, s, p),

  /** What the site is served of a published page. */
  served: (inst: Installation, s: Session, p: Project, id: string) =>
    call<{ data: Record<string, unknown> }>(inst, 'GET', `documents/${id}/json?state=published`, undefined, s, p),

  /** Uploads an image to a project. */
  async file(inst: Installation, s: Session, project: Project, filename: string, bytes: Uint8Array<ArrayBuffer>): Promise<Asset> {
    const form = new FormData()
    form.append('file', new Blob([bytes], { type: 'image/png' }), filename)
    const res = await fetch(`${inst.api}/api/v1/assets`, {
      method: 'POST',
      headers: { authorization: `Bearer ${s.token}`, 'X-Resotone-Project': project.id, accept: 'application/json' },
      body: form,
    })
    if (!res.ok) throw new Error(`POST /api/v1/assets answered ${res.status}: ${await res.text()}`)
    return (await res.json()) as Asset
  },

  /** An image with alt text, which a new project wants before a page uses it. */
  async usableFile(inst: Installation, s: Session, project: Project, filename: string, bytes: Uint8Array<ArrayBuffer>): Promise<Asset> {
    const asset = await seed.file(inst, s, project, filename, bytes)
    await call(inst, 'PATCH', `assets/${asset.id}`, { alt: filename }, s, project)
    return asset
  },

  /** Uploads an image to a project and moves it to the bin. */
  async fileInBin(inst: Installation, s: Session, project: Project, filename: string, bytes: Uint8Array<ArrayBuffer>): Promise<Asset> {
    const asset = await seed.file(inst, s, project, filename, bytes)
    await call(inst, 'DELETE', `assets/${asset.id}`, undefined, s, project)
    return asset
  },

  folder: (inst: Installation, s: Session, project: Project, name: string) =>
    call<{ id: string }>(inst, 'POST', 'asset-folders', { name }, s, project),

  /** Chooses the languages of the project's content. */
  languages: (inst: Installation, s: Session, p: Project, locales: string[]) =>
    call(inst, 'PUT', 'settings/languages', { locales, defaultLocale: locales[0], fallback: true }, s, p),

  /** Chooses the page the project opens on. */
  homePage: (inst: Installation, s: Session, p: Project, documentId: string) =>
    call(inst, 'PUT', 'settings/home', { documentId }, s, p),

  /** Makes a tag of the project. */
  tag: (inst: Installation, s: Session, p: Project, label: string) =>
    call(inst, 'POST', 'tags', { name: slug(label, 'tag'), label }, s, p),

  /** Puts tags on a page, by their names. */
  setTags: (inst: Installation, s: Session, p: Project, id: string, tags: string[]) =>
    call(inst, 'PATCH', `documents/${id}`, { tags }, s, p),

  /** Makes a list with values. */
  async list(inst: Installation, s: Session, p: Project, name: string, entries: ListValue[]) {
    await call(inst, 'POST', 'lists', { name, label: name }, s, p)
    await call(inst, 'POST', `lists/${name}/entries`, { entries }, s, p)
  },
  entries: async (inst: Installation, s: Session, p: Project, list: string) =>
    (await call<{ entries: ListValue[] }>(inst, 'GET', `lists/${list}/entries`, undefined, s, p)).entries,

  /** Moves a page to the bin. */
  binPage: (inst: Installation, s: Session, p: Project, id: string) => call(inst, 'DELETE', `documents/${id}`, undefined, s, p),

  /** Removes a member from an organisation. */
  async removeMember(inst: Installation, s: Session, org: Org, member: Session) {
    const { person } = await call<{ person: { id: string } }>(inst, 'GET', 'me', undefined, member)
    await call(inst, 'DELETE', `organisations/${org.id}/members/${person.id}`, undefined, s)
  },

  /** The HTTP status of a project's file, as its administrator asks for it. */
  async assetStatus(inst: Installation, s: Session, project: Project, id: string): Promise<number> {
    const res = await fetch(`${inst.api}/api/v1/assets/${id}`, {
      headers: { authorization: `Bearer ${s.token}`, 'X-Resotone-Project': project.id, accept: 'application/json' },
    })
    return res.status
  },

  me: (inst: Installation, s: Session) =>
    call<{ orgs: { id: string; projects: { id: string; role: string }[] }[] }>(inst, 'GET', 'me', undefined, s),
}
