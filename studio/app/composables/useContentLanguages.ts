// The languages a project's content is written in, and the one being edited
// (US-R120): one choice for the panel, the preview and the JSON, on every page
// of the project and in Global settings.
import { CONTENT_LOCALES } from '~/utils/components'
import { languageName } from '~/utils/media'
import { track } from '~/utils/telemetry'

export function useContentLanguages() {
  const { info } = useInstallation()
  const { project } = useWorkspace()
  const { locale: speaks } = useT()
  const of = project.value?.id ?? ''
  /** The project's own list; a project without one has `CONTENT_LOCALES`. */
  const own = useState<string[]>(`content-languages-${of}`, () => [])
  const chosen = useState<string>(`content-language-${of}`, () => '')

  const languages = computed<readonly string[]>(() => (own.value.length ? own.value : CONTENT_LOCALES))
  /** The language a required field must be filled in in, as the API decides it
   *  (internal/httpapi, mainLocale). */
  const main = computed(() => {
    const standard = info.value?.defaultLocale ?? ''
    return own.value.length && !own.value.includes(standard) ? own.value[0]! : standard
  })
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
    // Without an answer the list known so far is shown.
    own.value = await useResonans().locales().catch(() => own.value)
  }

  return { languages, main, language, options, load, own }
}
