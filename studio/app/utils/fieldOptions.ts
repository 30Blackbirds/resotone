// The fixed choices of the field settings, with what each is called. The
// values are the API's (internal/schema/fieldtypes.go); the words go through
// t() here so the dictionary test sees them.
import type { FieldType } from '~/composables/useResonans'
import type { Translate } from '~/utils/shell'
import type { ComponentKind } from '~/utils/components'

export interface Choice<V extends string = string> {
  value: V
  label: string
}

export const typeLabels = (t: Translate): Record<FieldType, string> => ({
  string: t('Text'),
  text: t('Textarea'),
  richtext: t('Rich text'),
  number: t('Number'),
  boolean: t('Yes or no'),
  date: t('Date'),
  asset: t('Asset'),
  enum: t('Option'),
  link: t('Link'),
  reference: t('Reference to a document'),
  blocks: t('Components'),
  component: t('Component'),
  mediaEmbed: t('Media embed'),
  datetime: t('Date and time (older form of Date)'),
  url: t('Web address (older form of Link)'),
  array: t('List of objects (older form of Components)'),
  navigation: t('Navigation items'),
})

export const assetKinds = (t: Translate): Choice[] => [
  { value: 'images', label: t('Images') },
  { value: 'videos', label: t('Videos') },
  { value: 'audio', label: t('Audio') },
  { value: 'documents', label: t('Documents') },
]

export const formats = (t: Translate): Choice[] => [
  { value: 'headings', label: t('Headings') },
  { value: 'boldItalic', label: t('Bold and italic') },
  { value: 'links', label: t('Links') },
  { value: 'lists', label: t('Lists') },
  { value: 'quotes', label: t('Quotes') },
  { value: 'images', label: t('Images') },
  { value: 'components', label: t('Components inside text') },
]
/** What a new rich text field allows. */
export const DEFAULT_FORMATS = ['headings', 'boldItalic', 'links', 'lists']

export const linkKinds = (t: Translate): Choice[] => [
  { value: 'page', label: t('Pages in this project') },
  { value: 'url', label: t('Web addresses') },
  { value: 'email', label: t('Email') },
  { value: 'asset', label: t('Files from Media') },
]
/** What a link field allows when it does not say. */
export const DEFAULT_LINK_KINDS = ['page', 'url']

export interface KindInfo extends Choice<ComponentKind> {
  icon: string
  /** The choice in New component, which says what the kind is for. */
  about: string
}

/** The kinds of component, in the order the list groups them. */
export const componentKinds = (t: Translate): KindInfo[] => [
  { value: 'content_type', label: t('Content type'), icon: 'file-text', about: t('Content type, can be a document') },
  { value: 'global', label: t('Global'), icon: 'globe', about: t('Global, edited in Global settings') },
  { value: 'nestable', label: t('Nestable'), icon: 'box', about: t('Nestable, goes inside other components') },
  { value: 'universal', label: t('Universal'), icon: 'layout-grid', about: t('Universal, both') },
]

/** The settings by name, for the messages that name one. */
export const settingLabels = (t: Translate): Record<string, string> => ({
  i18n: t('Translated'),
  required: t('Required'),
  default: t('Default value'),
  useAsTitle: t('Use as the title in lists and layers'),
  minLength: t('Shortest'),
  maxLength: t('Longest'),
  pattern: t('Pattern'),
  formatting: t('Allowed formatting'),
  min: t('Smallest'),
  max: t('Largest'),
  integer: t('Whole numbers only'),
  includeTime: t('Include time'),
  earliest: t('Earliest'),
  latest: t('Latest'),
  assetKinds: t('Allowed files'),
  requireAlt: t('Require alt text'),
  multiple: t('Several values'),
  options: t('Choices'),
  optionNames: t('Names of the choices'),
  list: t('Choices come from'),
  display: t('Show as'),
  allow: t('Allowed components'),
  minItems: t('Fewest'),
  maxItems: t('Most'),
  component: t('Component'),
  refs: t('Content types'),
  linkKinds: t('Can link to'),
  newTab: t('Allow opening in a new tab'),
  sites: t('Allowed sites'),
})
