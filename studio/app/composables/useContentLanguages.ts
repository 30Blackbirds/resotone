// The languages a project's content is written in, and the one being edited
// (US-R120): one choice for the panel, the preview and the JSON, on every page
// of the project and in Global settings.
import type { ReadLanguages } from '~/composables/useResonans'
import { CONTENT_LOCALES } from '~/utils/components'
import { languageName } from '~/utils/media'
import { track } from '~/utils/telemetry'

export function useContentLanguages() {
  const { info } = useInstallation()
  const { project } = useWorkspace()
  const { locale: speaks } = useT()
  const of = project.value?.id ?? ''
  /** As the project's settings have them; null until they are read. */
  const setting = useState<ReadLanguages | null>(`content-languages-${of}`, () => null)
  const chosen = useState<string>(`content-language-${of}`, () => '')

  /** A project that chose none is written in `CONTENT_LOCALES`. */
  const languages = computed<readonly string[]>(() => (setting.value?.chosen ? setting.value.locales : CONTENT_LOCALES))
  /** The language a required field must be filled in in. */
  const main = computed(() => setting.value?.defaultLocale ?? info.value?.defaultLocale ?? '')
  const language = computed<string>({
    get: () => [chosen.value, main.value].find((l) => languages.value.includes(l)) ?? languages.value[0]!,
    set: (l) => {
      chosen.value = l
      track('editor.language_switched', { locale: l })
    },
  })
  const options = computed(() => languages.value.map((l) => ({ value: l, label: languageName(l, speaks.value) })))

  /** Reads the list again: it is changed in the project's settings. */
  async function load() {
    // Without an answer what is known so far is shown.
    setting.value = await useResonans().languages().catch(() => setting.value)
  }

  return { languages, main, language, options, load, setting }
}
