// The icons Studio's grundtone components draw, by name, for GTIcon's
// registry (plugins/grundtone.ts). Only these are bundled.
import { pixelIconRegistry as iconRegistry } from '@grundtone/icons'
import type { IconRegistry } from '@grundtone/vue'

/** Every icon Studio draws. All are grundtone's: a missing one is made there. */
export const STUDIO_ICONS = {
  eye: iconRegistry.eye,
  'eye-off': iconRegistry['eye-off'],
  search: iconRegistry.search,
  close: iconRegistry.close,
  upload: iconRegistry.upload,
  file: iconRegistry.file,
  folder: iconRegistry.folder,
  list: iconRegistry.list,
  layers: iconRegistry.layers,
  menu: iconRegistry.menu,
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
  download: iconRegistry.download,
  trash: iconRegistry.trash,
  box: iconRegistry.box,
  'building-2': iconRegistry['building-2'],
  'app-window': iconRegistry['app-window'],
  image: iconRegistry.image,
  link: iconRegistry.link,
  'layout-grid': iconRegistry['layout-grid'],
  tag: iconRegistry.tag,
  globe: iconRegistry.globe,
  send: iconRegistry.send,
  'file-text': iconRegistry['file-text'],
  'help-circle': iconRegistry['help-circle'],
  key: iconRegistry.key,
  'info-circle': iconRegistry['info-circle'],
  'alert-triangle': iconRegistry['alert-triangle'],
  'arrow-left': iconRegistry['arrow-left'],
  'arrow-right': iconRegistry['arrow-right'],
  'chevron-up': iconRegistry['chevron-up'],
  'grip-vertical': iconRegistry['grip-vertical'],
  music: iconRegistry.music,
  calendar: iconRegistry.calendar,
  pencil: iconRegistry.pencil,
} satisfies IconRegistry

/** The names Studio may pass to GTIcon. */
export type StudioIcon = keyof typeof STUDIO_ICONS
