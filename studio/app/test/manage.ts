// What the dialogs that remove, delete and move need in a test: the real
// clients over a fake API, and the components they are built from.
import { flushPromises } from '@vue/test-utils'
import { vi } from 'vitest'

type Answer = unknown | (() => unknown)
const answers = new Map<string, Answer>()
/** The requests made: "METHOD path", the body and the If-Match header. */
export const request = vi.fn(async (path: string, opts: { method?: string; body?: unknown; headers?: Record<string, string> } = {}) => {
  const key = `${opts.method ?? 'GET'} ${path}`
  if (!answers.has(key)) throw new Error(`the test has no answer for ${key}`)
  const a = answers.get(key)
  return typeof a === 'function' ? a() : a
})
/** Answers a request, until the next clearRequests(). */
export const answer = (key: string, a: Answer) => answers.set(key, a)
export const refuse = (key: string, statusCode: number, code?: string) =>
  answers.set(key, () => Promise.reject(Object.assign(new Error('refused'), { statusCode, data: code ? { code } : {} })))
export function clearRequests() {
  answers.clear()
  request.mockClear()
}
/** Every request but the reads, as [key, body, If-Match]. */
export const writes = () =>
  request.mock.calls
    .filter(([, o]) => o?.method && o.method !== 'GET')
    .map(([path, o]) => [`${o!.method} ${path}`, o!.body, o!.headers?.['If-Match']])

/** The clients as globals, over `request`; `api` adds what useResonans gives. */
export async function stubManage(api: Record<string, unknown> = {}) {
  vi.stubGlobal('useResonans', () => ({ request, ...api }))
  vi.stubGlobal('useOrganisations', (await import('~/composables/useOrganisations')).useOrganisations)
  vi.stubGlobal('useConfirmed', (await import('~/composables/useConfirmed')).useConfirmed)
}

export const manageComponents = async () => ({
  DangerRefusal: (await import('~/components/danger/Refusal.vue')).default,
  DangerRow: (await import('~/components/danger/Row.vue')).default,
  DangerConfirmAddress: (await import('~/components/danger/ConfirmAddress.vue')).default,
  OrganisationContacts: (await import('~/components/organisation/Contacts.vue')).default,
  OrganisationDeleteDialog: (await import('~/components/organisation/DeleteDialog.vue')).default,
  OrganisationEditDialog: (await import('~/components/organisation/EditDialog.vue')).default,
  OrganisationManage: (await import('~/components/organisation/Manage.vue')).default,
  OrganisationRemoveDialog: (await import('~/components/organisation/RemoveDialog.vue')).default,
  ProjectDeleteDialog: (await import('~/components/project/DeleteDialog.vue')).default,
  ProjectMoveDialog: (await import('~/components/project/MoveDialog.vue')).default,
})

// Dialogs are teleported to <body>, so these read the document.
const all = <E extends Element>(sel: string) => [...document.body.querySelectorAll<E>(sel)]
export const button = (name: string) =>
  all<HTMLButtonElement>('button').filter((b) => (b.getAttribute('aria-label') ?? b.textContent)?.trim() === name).at(-1)
export async function press(name: string) {
  const b = button(name)
  if (!b) throw new Error(`no button ${name}`)
  b.click()
  await flushPromises()
}
/** The field with this label, required or not. */
export function field(label: string) {
  const l = all<HTMLLabelElement>('label').find((x) => x.textContent?.trim().startsWith(label))
  const el = l && document.getElementById(l.htmlFor)
  if (!el) throw new Error(`no field ${label}`)
  return el as HTMLInputElement
}
export async function type(label: string, value: string) {
  const f = field(label)
  f.value = value
  f.dispatchEvent(new Event(f.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
  await flushPromises()
}
export async function submit() {
  all('form').at(-1)!.dispatchEvent(new Event('submit', { cancelable: true }))
  await flushPromises()
}
export const dialogText = () => all('[role="dialog"], [role="alertdialog"]').at(-1)?.textContent ?? ''
