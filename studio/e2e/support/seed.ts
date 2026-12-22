// Arranges what a scenario's "Given" needs straight through the API, the way
// a person would through the screens, only faster: accounts, organisations,
// projects and invitations. What the scenario is about is always done in the
// browser; this only sets the stage.
import { band, organisation } from '../../test/fake'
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

  forgotPassword: (inst: Installation, email: string) => call(inst, 'POST', 'auth/password/forgot', { email }),

  /** Uploads an image to a project and moves it to the bin. */
  async fileInBin(inst: Installation, s: Session, project: Project, filename: string, bytes: Uint8Array<ArrayBuffer>): Promise<Asset> {
    const form = new FormData()
    form.append('file', new Blob([bytes], { type: 'image/png' }), filename)
    const res = await fetch(`${inst.api}/api/v1/assets`, {
      method: 'POST',
      headers: { authorization: `Bearer ${s.token}`, 'X-Resotone-Project': project.id, accept: 'application/json' },
      body: form,
    })
    if (!res.ok) throw new Error(`POST /api/v1/assets answered ${res.status}: ${await res.text()}`)
    const asset = (await res.json()) as Asset
    await call(inst, 'DELETE', `assets/${asset.id}`, undefined, s, project)
    return asset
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
