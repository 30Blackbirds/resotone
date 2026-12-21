// The icons Studio's grundtone components draw, by name, for GTIcon's
// registry (plugins/grundtone.ts). Only these are bundled.
//
// TODO(grundtone): the four shell icons below are not in @grundtone/icons
// 3.7.0 (asked of the grundtone line lead, 2026-12-20; still missing
// 2026-12-21). They are Lucide icons (ISC licence, lucide.dev), the set the
// redesign uses, written in grundtone's IconDefinition shape so GTIcon draws
// them like its own. Delete each one here when @grundtone/icons ships it.
import { iconRegistry } from '@grundtone/icons'
import type { IconRegistry } from '@grundtone/vue'

const lucide = (body: string) => ({ body, viewBox: '0 0 24 24', category: 'lucide' })

const SHELL_ICONS: IconRegistry = {
  'circle-help': lucide('<circle cx="12" cy="12" r="10"/><path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3"/><path d="M12 17h.01"/>'),
  globe: lucide('<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/>'),
  send: lucide('<path d="m22 2-7 20-4-9-9-4Z"/><path d="M22 2 11 13"/>'),
  'file-text': lucide(
    '<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M10 9H8M16 13H8M16 17H8"/>',
  ),
}

/** Every icon Studio draws: grundtone's own that it uses, then the shell's. */
export const STUDIO_ICONS: IconRegistry = {
  eye: iconRegistry.eye,
  'eye-off': iconRegistry['eye-off'],
  search: iconRegistry.search,
  check: iconRegistry.check,
  close: iconRegistry.close,
  upload: iconRegistry.upload,
  file: iconRegistry.file,
  folder: iconRegistry.folder,
  list: iconRegistry.list,
  users: iconRegistry.users,
  settings: iconRegistry.settings,
  'external-link': iconRegistry['external-link'],
  plus: iconRegistry.plus,
  activity: iconRegistry.activity,
  'sliders-horizontal': iconRegistry['sliders-horizontal'],
  'chevron-down': iconRegistry['chevron-down'],
  'log-out': iconRegistry['log-out'],
  user: iconRegistry.user,
  keyboard: iconRegistry.keyboard,
  'book-open': iconRegistry['book-open'],
  braces: iconRegistry.braces,
  'message-square': iconRegistry['message-square'],
  mail: iconRegistry.mail,
  copy: iconRegistry.copy,
  box: iconRegistry.box,
  'building-2': iconRegistry['building-2'],
  'app-window': iconRegistry['app-window'],
  image: iconRegistry.image,
  'layout-grid': iconRegistry['layout-grid'],
  tag: iconRegistry.tag,
  ...SHELL_ICONS,
}

/** The names Studio may pass to GTIcon. */
export type StudioIcon = keyof typeof STUDIO_ICONS
