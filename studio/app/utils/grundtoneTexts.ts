// The texts grundtone components bring with them, in the interface language:
// their own defaults are English. A text that belongs to one place only is
// passed there; the ones several places share are here.
import type {
  CommandPaletteProps,
  CopyBoxProps,
  DialogDefaults,
  FileUploadProps,
  OverflowMenuItem,
  SortableAnnounceContext,
  TagInputProps,
  TextareaProps,
} from '@grundtone/vue'
import type { Translate } from '~/utils/shell'

/** Every dialog is a window on the desk (redesign §4.10), and its close button
 *  is named in the interface language. The name is read when a dialog asks for
 *  it, so it is never older than the language. */
export const dialogDefaults = (t: Translate): DialogDefaults => ({
  variant: 'window',
  closePosition: 'start',
  titleAlign: 'center',
  transition: 'rise',
  get closeLabel() {
    return t('Close')
  },
})

/** What is read out when a row has moved, however it was moved. */
export const movedText = (t: Translate) => (c: Pick<SortableAnnounceContext, 'text' | 'position' | 'total'>) =>
  t('{name} is number {n} of {total}', { name: c.text, n: c.position, total: c.total })

/** Move up and Move down in the menu of row `i`, for those who cannot drag. */
export const moveItems = (t: Translate, i: number, total: number): OverflowMenuItem[] => [
  { label: t('Move up'), value: 'up', disabled: i === 0 },
  { label: t('Move down'), value: 'down', disabled: i === total - 1 },
]

/** The buttons and messages of a GTCopyBox. */
export const copyTexts = (t: Translate): Required<Pick<CopyBoxProps, 'copyText' | 'copiedText' | 'failedText' | 'failedHint'>> => ({
  copyText: t('Copy'),
  copiedText: t('Copied'),
  failedText: t('Could not copy'),
  failedHint: t('The text is selected. Copy it from there.'),
})

type UploadTexts = Required<
  Pick<FileUploadProps, 'dropText' | 'browseText' | 'maxSizeLabel' | 'tooLargeMessage' | 'removeFileLabel' | 'locale'>
>

export function uploadTexts(t: Translate, locale: string): UploadTexts {
  return {
    dropText: t('Drop files here or'),
    browseText: t('click to choose'),
    maxSizeLabel: (max) => t('At most {max}', { max }),
    tooLargeMessage: (name, max) => t('{name} is larger than {max}.', { name, max }),
    removeFileLabel: (name) => t('Remove {name}', { name }),
    locale,
  }
}

type TagTexts = Required<Pick<TagInputProps, 'removeLabel' | 'addedText' | 'removedText' | 'duplicateText'>>

/** What a GTTagInput calls its buttons, and what it reads out. */
export const tagTexts = (t: Translate): TagTexts => ({
  removeLabel: (value) => t('Remove {name}', { name: value }),
  addedText: (values) => t('Added {names}', { names: values.join(', ') }),
  removedText: (value) => t('Removed {name}', { name: value }),
  duplicateText: (value) => t('{name} is already added', { name: value }),
})

/** The counter under a GTTextarea with `max-chars`. */
export const counterTexts = (t: Translate): Required<Pick<TextareaProps, 'counterText' | 'overLimitText'>> => ({
  counterText: (n) => t('Characters left: {n}', { n }),
  overLimitText: (n) => t('Characters over the limit: {n}', { n }),
})

/** The spoken names of the keys Studio shows as symbols. */
export const keyNames = (t: Translate): NonNullable<CommandPaletteProps['keyNames']> => ({
  up: t('Arrow up'),
  down: t('Arrow down'),
  enter: t('Enter'),
  esc: t('Escape'),
  shift: t('Shift'),
})
