<script setup lang="ts">
// Languages (US-R313): which ones the project has, the default one, and
// whether a site gets the default language's text where a translation is
// missing. Text in a language that is taken away is kept, and neither shown nor
// delivered, so that is asked about first.
import { GTCheckbox, GTSelect } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import LanguagesField from '~/components/project/LanguagesField.vue'
import SettingsPage from '~/components/settings/SettingsPage.vue'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { cloneJson } from '~/utils/cloneJson'
import { apiError } from '~/utils/editor/errors'
import { languageName } from '~/utils/media'
import { languageCodesOnly } from '~/utils/projects'
import { yesNo } from '~/utils/settingsPages'

const { t, locale } = useT()
// The editor's language menu reads the same, so it follows at once.
const { languages, main, setting, load } = useContentLanguages()
const form = reactive({ locales: [] as string[], defaultLocale: '', fallback: true })
const stored = computed(() => ({ locales: [...languages.value], defaultLocale: main.value, fallback: setting.value?.fallback ?? true }))
const fill = () => Object.assign(form, cloneJson(stored.value))
/** Typed and no language code yet: the field says why. */
const unfinished = ref('')
const error = ref('')
const ready = ref(false)
onMounted(async () => {
  await load()
  fill()
  ready.value = true
})
const dirty = computed(() => ready.value && (!!unfinished.value.trim() || JSON.stringify(form) !== JSON.stringify(stored.value)))

const named = (l: string) => ({ value: l, label: `${languageName(l, locale.value)} (${l})` })
const values = computed(() =>
  ready.value
    ? [
        { label: t('Languages'), value: stored.value.locales.map((l) => named(l).label).join(', ') },
        { label: t('Default language'), value: named(stored.value.defaultLocale).label },
        { label: t('Fall back to the default language when a translation is missing'), value: yesNo(t, stored.value.fallback) },
      ]
    : [],
)
watch(
  () => form.locales,
  (all) => {
    error.value = ''
    // The default is always one of them.
    if (all.length && !all.includes(form.defaultLocale)) form.defaultLocale = all[0]!
  },
)

// --- asking before a language is hidden ---------------------------------------
const removed = computed(() => stored.value.locales.filter((l) => !form.locales.includes(l)))
const asking = ref(false)
let answer: (yes: boolean) => void = () => {}
function confirm(): boolean | Promise<boolean> {
  error.value = ''
  if (unfinished.value.trim()) error.value = languageCodesOnly(t)
  else if (!form.locales.length) error.value = t('Choose at least one language')
  if (error.value || !removed.value.length) return !error.value
  asking.value = true
  return new Promise((resolve) => (answer = resolve))
}
watch(asking, (open) => open || answer(false), { flush: 'post' })
function hide() {
  answer(true)
  asking.value = false
}

async function save() {
  try {
    setting.value = await useResonans().setLanguages({ ...form })
    fill()
    return true
  } catch (e) {
    const { code, data } = apiError(e)
    if (code === 'unknown_locale') error.value = t('Unknown language code: {code}', { code: String(data.locale) })
    else if (code === 'invalid_locales') error.value = languageCodesOnly(t)
    else throw e
    return false
  }
}
</script>

<template>
  <SettingsPage page="languages" :title="t('Languages')" :values="values" :dirty="dirty" :problem="ready && !setting ? t('Could not load the languages.') : ''" :confirm="confirm" :save="save">
    <LanguagesField v-model="form.locales" v-model:text="unfinished" :error-text="error" :disabled="!ready" />
    <GTSelect v-model="form.defaultLocale" placeholder="" name="default-language" :label="t('Default language')" :help-text="t('A translated field that must be filled in must be so in this language.')" :options="form.locales.map(named)" :disabled="!ready" />
    <GTCheckbox v-model="form.fallback" name="fallback" :label="t('Fall back to the default language when a translation is missing')" :help-text="t('Off: a site gets an empty field.')" :disabled="!ready" />
    <ConfirmDialog
      v-model:open="asking"
      action="hide_language"
      :title="t('Values in {language} will be hidden', { language: removed.join(', ') })"
      :confirm-label="t('Hide them')"
      :cancel-label="t('Cancel')"
      destructive
      @confirm="hide"
    >
      <p>{{ t('They are kept, and neither shown in Studio nor delivered to sites. Add the language again to have them back.') }}</p>
    </ConfirmDialog>
  </SettingsPage>
</template>
