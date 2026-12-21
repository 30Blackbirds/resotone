// GTFileUpload's own texts in the interface language; its defaults are Danish.
import type { FileUploadProps } from '@grundtone/vue'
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
