// The rules of Studio's shell (US-R100-R106, US-R160-R163): which sections,
// menu items, palette rows and shortcuts a person gets. Pure, so each rule is
// tested without a browser; the components only draw what these return.
//
// Labels are passed through `t` here, with the English text written out, so
// the dictionary check (i18n.test.ts) sees every key.
import type { TParams } from '~/composables/useT'
import { atLeast, type ProjectRole, type WorkspaceOrg, type WorkspaceProject } from '~/utils/workspace'

export type Translate = (key: string, params?: TParams) => string

/** The sections that open as an overlay over the open page (US-R101). */
export const OVERLAY_SECTIONS = ['media', 'global', 'components', 'lists', 'tags', 'activity', 'settings'] as const
export type SectionId = (typeof OVERLAY_SECTIONS)[number]

export function isSection(v: unknown): v is SectionId {
  return typeof v === 'string' && (OVERLAY_SECTIONS as readonly string[]).includes(v)
}

export interface Section {
  id: SectionId
  label: string
  icon: string
  /** The lowest project role that may open it. */
  minRole: ProjectRole
}

/** Every overlay section, in menu bar order. */
export function sections(t: Translate): Section[] {
  return [
    { id: 'media', label: t('Media'), icon: 'image', minRole: 'viewer' },
    { id: 'global', label: t('Global settings'), icon: 'globe', minRole: 'viewer' },
    { id: 'components', label: t('Components'), icon: 'layout-grid', minRole: 'viewer' },
    { id: 'lists', label: t('Lists'), icon: 'list', minRole: 'viewer' },
    { id: 'tags', label: t('Tags'), icon: 'tag', minRole: 'viewer' },
    { id: 'activity', label: t('Activity'), icon: 'activity', minRole: 'viewer' },
    { id: 'settings', label: t('Project settings'), icon: 'sliders-horizontal', minRole: 'admin' },
  ]
}

/** What the menu bar shows inside a project: the sections as words, then the
 *  icon tools on the right. A section the role cannot use is left out, never
 *  shown as a dead click (US-R100). */
export function menuBarSections(t: Translate, role: ProjectRole | null): { words: Section[]; tools: Section[] } {
  const usable = sections(t).filter((s) => atLeast(role, s.minRole))
  const TOOLS: SectionId[] = ['activity', 'settings']
  return { words: usable.filter((s) => !TOOLS.includes(s.id)), tools: usable.filter((s) => TOOLS.includes(s.id)) }
}

/** The pages outside a project (US-R100): normal pages, not overlays. */
export function desktopPages(t: Translate): { path: string; label: string }[] {
  return [
    { path: '/', label: t('Projects') },
    { path: '/organization', label: t('Members') },
  ]
}

// --- New (US-R102) ---

export type NewItemId = 'document' | 'upload' | 'component' | 'project' | 'organisation'

export interface MenuItem<Id extends string = string> {
  id: Id
  label: string
  icon: string
  /** Items of one group sit together, a line between groups. */
  group: string
}

export interface ShellContext {
  /** The open project's role, or null outside a project. */
  role: ProjectRole | null
  projectOpen: boolean
  /** Whether new organisations may be made here (not in dev mode). */
  canCreateOrg: boolean
}

/** The New menu: the project's items for the roles that may make them, then
 *  a project and an organisation. */
export function newMenuItems(t: Translate, ctx: ShellContext): MenuItem<NewItemId>[] {
  const items: MenuItem<NewItemId>[] = []
  if (ctx.projectOpen && atLeast(ctx.role, 'editor')) {
    items.push({ id: 'document', label: t('Document'), icon: 'file-text', group: 'project' })
    items.push({ id: 'upload', label: t('Upload media'), icon: 'upload', group: 'project' })
  }
  if (ctx.projectOpen && atLeast(ctx.role, 'admin')) {
    items.push({ id: 'component', label: t('Component or content type'), icon: 'box', group: 'project' })
  }
  items.push({ id: 'project', label: t('Project'), icon: 'app-window', group: 'workspace' })
  if (ctx.canCreateOrg) items.push({ id: 'organisation', label: t('Organisation'), icon: 'building-2', group: 'workspace' })
  return items
}

// --- The command palette (US-R103, US-R104) ---

export type PaletteGroup = 'pages' | 'goto' | 'projects' | 'actions'
export type LampState = 'published' | 'draft' | 'changed' | 'scheduled' | 'failed'

export interface PaletteItem {
  /** Unique within the palette, e.g. "goto:media" or "action:log-out". */
  key: string
  group: PaletteGroup
  title: string
  /** Grey text after the title: a slug or an organisation. */
  detail?: string
  icon: string
  lamp?: LampState
}

export function paletteGroupLabel(t: Translate, g: PaletteGroup): string {
  return { pages: t('Pages'), goto: t('Go to'), projects: t('Projects'), actions: t('Actions') }[g]
}

export type ActionId =
  | 'new-document'
  | 'publish'
  | 'upload'
  | 'new-project'
  | 'new-organisation'
  | 'shortcuts'
  | 'log-out'

export interface PaletteContext extends ShellContext {
  /** A document is open in the editor, so "Publish this page" has a target. */
  documentOpen: boolean
}

/** The actions, each only where it can run (US-R104). */
export function paletteActions(t: Translate, ctx: PaletteContext): PaletteItem[] {
  const a = (id: ActionId, title: string, icon: string): PaletteItem => ({ key: `action:${id}`, group: 'actions', title, icon })
  const out: PaletteItem[] = []
  if (ctx.projectOpen && atLeast(ctx.role, 'editor')) out.push(a('new-document', t('New document'), 'file-text'))
  if (ctx.projectOpen && ctx.documentOpen && atLeast(ctx.role, 'publisher')) out.push(a('publish', t('Publish this page'), 'send'))
  if (ctx.projectOpen && atLeast(ctx.role, 'editor')) out.push(a('upload', t('Upload media'), 'upload'))
  out.push(a('new-project', t('New project'), 'app-window'))
  if (ctx.canCreateOrg) out.push(a('new-organisation', t('New organisation'), 'building-2'))
  out.push(a('shortcuts', t('Keyboard shortcuts'), 'keyboard'))
  out.push(a('log-out', t('Log out'), 'log-out'))
  return out
}

/** "Go to": the open project's sections, as the role allows. */
export function paletteSections(t: Translate, ctx: ShellContext): PaletteItem[] {
  if (!ctx.projectOpen) return []
  return sections(t)
    .filter((s) => atLeast(ctx.role, s.minRole))
    .map((s) => ({ key: `goto:${s.id}`, group: 'goto', title: s.label, icon: s.icon }))
}

/** "Projects": every project the person can open except the open one, with
 *  its organisation as detail. */
export function paletteProjects(orgs: WorkspaceOrg[], openId: string | null): PaletteItem[] {
  return orgs.flatMap((o) =>
    o.projects
      .filter((p) => p.id !== openId)
      .map((p) => ({ key: `project:${p.id}`, group: 'projects' as const, title: p.name, detail: o.name, icon: 'app-window' })),
  )
}

/** A document the palette can open: what the list call returns. */
export interface PaletteDocument {
  id: string
  type: string
  slug: string
  title: string
  status: 'draft' | 'published'
}

/** "Pages": the open project's documents, by title with the slug as detail
 *  and the status lamp. Only what the server listed for this person is here,
 *  so nobody finds a page they cannot read (US-R103). */
export function palettePages(docs: PaletteDocument[]): PaletteItem[] {
  return docs.map((d) => ({
    key: `page:${d.type}/${d.id}`,
    group: 'pages' as const,
    title: d.title || d.slug,
    detail: d.slug,
    icon: 'file-text',
    lamp: d.status === 'published' ? 'published' : 'draft',
  }))
}

const GROUP_ORDER: PaletteGroup[] = ['pages', 'goto', 'projects', 'actions']

/** The rows for `query`: each group in order, keeping only rows whose title
 *  or detail contains the query, ignoring case. An empty query keeps all. */
export function filterPalette(items: PaletteItem[], query: string): PaletteItem[] {
  const q = query.trim().toLocaleLowerCase()
  const hit = (i: PaletteItem) => !q || i.title.toLocaleLowerCase().includes(q) || !!i.detail?.toLocaleLowerCase().includes(q)
  return GROUP_ORDER.flatMap((g) => items.filter((i) => i.group === g && hit(i)))
}

/** The selection after moving `delta` rows from `index`, wrapping round at
 *  both ends (US-R103). */
export function moveSelection(index: number, delta: number, length: number): number {
  if (length <= 0) return 0
  return (((index + delta) % length) + length) % length
}

// --- Keyboard shortcuts (US-R105, US-R106) ---
// TODO(grundtone): isMac, keyLabel, matchShortcut and isTypingTarget are a
// keyboard-shortcut helper asked of @grundtone/utils (2026-12-21); local until
// it ships.

export type ShortcutId = 'save' | 'publish' | 'undo' | 'redo' | 'search' | 'close' | 'help'

export interface Shortcut {
  id: ShortcutId
  label: string
  /** "mod" is ⌘ on a Mac and Ctrl elsewhere. */
  keys: string[]
}

export function shortcuts(t: Translate): Shortcut[] {
  return [
    { id: 'save', label: t('Save'), keys: ['mod', 'S'] },
    { id: 'publish', label: t('Publish'), keys: ['mod', 'shift', 'P'] },
    { id: 'undo', label: t('Undo'), keys: ['mod', 'Z'] },
    { id: 'redo', label: t('Redo'), keys: ['mod', 'shift', 'Z'] },
    { id: 'search', label: t('Search pages, projects and actions'), keys: ['mod', 'K'] },
    { id: 'close', label: t('Close overlay or dialog'), keys: ['Esc'] },
    { id: 'help', label: t('Show shortcuts'), keys: ['?'] },
  ]
}

/** Whether the person is on a Mac, from navigator.platform or userAgent. */
export function isMac(platform: string): boolean {
  return /mac|iphone|ipad|ipod/i.test(platform)
}

/** How a key is written on this platform: ⌘ and ⇧ on a Mac, Ctrl and Shift
 *  elsewhere. */
export function keyLabel(key: string, mac: boolean): string {
  if (key === 'mod') return mac ? '⌘' : 'Ctrl'
  if (key === 'shift') return mac ? '⇧' : 'Shift'
  return key
}

/** A keyboard event's parts the shortcuts read. */
export interface KeyPress {
  key: string
  metaKey: boolean
  ctrlKey: boolean
  shiftKey: boolean
  altKey: boolean
}

/** The shortcut a key press means, or null. `typing` is whether focus is in
 *  a text field: there plain keys such as ? are text, and only ⌘/Ctrl
 *  combinations and Esc are shortcuts. */
export function matchShortcut(e: KeyPress, mac: boolean, typing: boolean): ShortcutId | null {
  const mod = mac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey
  const k = e.key.toLowerCase()
  if (mod && !e.altKey) {
    if (k === 's' && !e.shiftKey) return 'save'
    if (k === 'p' && e.shiftKey) return 'publish'
    if (k === 'z') return e.shiftKey ? 'redo' : 'undo'
    if (k === 'y' && !mac && !e.shiftKey) return 'redo'
    if (k === 'k' && !e.shiftKey) return 'search'
    return null
  }
  if (e.metaKey || e.ctrlKey || e.altKey) return null
  if (e.key === 'Escape') return 'close'
  if (e.key === '?' && !typing) return 'help'
  return null
}

/** Whether `el` takes text, so plain keys typed in it are not shortcuts. */
export function isTypingTarget(el: Element | null): boolean {
  if (!el) return false
  const tag = el.tagName
  if (tag === 'TEXTAREA' || tag === 'SELECT') return true
  if (tag === 'INPUT') {
    const type = (el as HTMLInputElement).type
    return !['button', 'checkbox', 'radio', 'submit', 'reset', 'range', 'color', 'file', 'image'].includes(type)
  }
  return (el as HTMLElement).isContentEditable === true
}

// --- Help (US-R160-R163) ---

export interface InstallationInfo {
  name: string
  version: string
  publicUrl: string
  defaultLocale: string
  supportAddress?: string
  links: { documentation?: string; changelog?: string; reportProblem?: string }
}

export type HelpItemId = 'documentation' | 'api' | 'shortcuts' | 'changelog' | 'report' | 'support'

export interface HelpItem extends MenuItem<HelpItemId> {
  /** Opened in a new tab (or the mail program); none for a dialog. */
  href?: string
  hint?: string
}

/** The Help menu: each link only when the installation has an address for
 *  it, the API reference only inside a project. */
export function helpItems(t: Translate, info: InstallationInfo | null, project: WorkspaceProject | null): HelpItem[] {
  const out: HelpItem[] = []
  const l = info?.links ?? {}
  if (l.documentation) out.push({ id: 'documentation', label: t('Documentation'), icon: 'book-open', group: 'learn', href: l.documentation })
  if (project) out.push({ id: 'api', label: t('API reference for {project}', { project: project.name }), icon: 'braces', group: 'learn' })
  out.push({ id: 'shortcuts', label: t('Keyboard shortcuts'), icon: 'keyboard', group: 'learn', hint: '?' })
  if (l.changelog) out.push({ id: 'changelog', label: t("What's new"), icon: 'activity', group: 'learn', href: l.changelog })
  if (l.reportProblem) {
    out.push({ id: 'report', label: t('Report a problem'), icon: 'message-square', group: 'reach', href: reportProblemUrl(l.reportProblem, info?.version) })
  }
  if (info?.supportAddress) {
    out.push({ id: 'support', label: t('Contact support'), icon: 'mail', group: 'reach', href: `mailto:${info.supportAddress}` })
  }
  return out
}

/** The new-issue address with the installed version filled in, and nothing
 *  else: the issue starts empty of anything personal (US-R162). */
export function reportProblemUrl(base: string, version: string | undefined): string {
  if (!version) return base
  try {
    const u = new URL(base)
    if (!u.searchParams.has('body')) u.searchParams.set('body', `Resotone version: ${version}\n\n`)
    return u.toString()
  } catch {
    return base
  }
}

/** The Help menu's last line (US-R163). */
export function versionLine(t: Translate, info: InstallationInfo | null, failed: boolean): string {
  if (!info?.version) return failed ? t('Version not available') : ''
  return t('Resotone v{version} · self-hosted', { version: info.version })
}

/** The API reference's example call (US-R161). It follows the delivery API as
 *  it is today: the installation's delivery token, and the project named by
 *  the X-Scope-OrgID header. The token is a placeholder: Studio never prints a
 *  real one. */
export function apiExample(info: Pick<InstallationInfo, 'publicUrl' | 'defaultLocale'>, projectId: string, slug = 'home'): string {
  const base = info.publicUrl.replace(/\/+$/, '')
  const locale = encodeURIComponent(info.defaultLocale || 'en')
  return [
    `curl "${base}/delivery/v1/page/${encodeURIComponent(slug)}?locale=${locale}" \\`,
    '  -H "Authorization: Bearer <delivery token>" \\',
    `  -H "X-Scope-OrgID: ${projectId}"`,
  ].join('\n')
}

// --- Keeping unsaved work (US-R057) ---

/** What to say when a save is refused because access changed, or null for
 *  any other failure. The page keeps what was typed either way. */
export function saveRefusal(t: Translate, status: number | undefined): string | null {
  if (status === 403) return t('You no longer have edit access. Your text is still here; copy it before you leave the page.')
  if (status === 404) return t('This project or page no longer exists. Your text is still here; copy it before you leave the page.')
  return null
}

/** The HTTP status of a failed $fetch, if it has one. */
export function errorStatus(e: unknown): number | undefined {
  const x = e as { statusCode?: number; status?: number; response?: { status?: number } } | null
  return x?.statusCode ?? x?.status ?? x?.response?.status
}
