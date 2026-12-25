// The texts grundtone components bring with them, in the interface language:
// their own defaults are English. A text that belongs to one place only is
// passed there; the ones several places share are here.
import type { CommandPaletteProps, FileUploadProps, TextareaProps } from '@grundtone/vue'
import type { Translate } from '~/utils/shell'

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
