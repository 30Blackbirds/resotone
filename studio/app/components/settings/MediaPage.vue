<script setup lang="ts">
// Media (US-R314): what may be uploaded. The rules are for new files; those in
// Media stay, and are marked there when they break one.
import { GTCheckbox, GTInput, GTTagInput } from '@grundtone/vue'
import { formatBytes } from '@grundtone/utils'
import SettingsPage from '~/components/settings/SettingsPage.vue'
import { errorText } from '~/utils/errorText'
import { tagTexts } from '~/utils/grundtoneTexts'
import type { MediaRules } from '~/utils/media'
import { parseSize, typeName, typeNamed } from '~/utils/mediaRules'
import { yesNo } from '~/utils/settingsPages'

const { t, locale } = useT()
const api = useResonans()
const form = reactive({ size: '', types: [] as string[], requireAlt: false })
const stored = ref(JSON.stringify(form))
const limit = ref<MediaRules>({ maxBytes: 0, allowedTypes: [], requireAlt: false })
const problem = ref('')
const ready = ref(false)
const unfinished = ref('')
const errors = reactive({ size: '', types: '' })

const inWords = (bytes: number) => formatBytes(bytes, locale.value)
function show(r: MediaRules & { limit: MediaRules }) {
  Object.assign(form, { size: inWords(r.maxBytes), types: r.allowedTypes.map(typeName), requireAlt: r.requireAlt })
  stored.value = JSON.stringify(form)
  limit.value = r.limit
}
onMounted(async () => {
  try {
    show(await api.mediaRules())
    ready.value = true
  } catch (e) {
    problem.value = errorText(t, e)
  }
})
const dirty = computed(() => ready.value && (!!unfinished.value.trim() || JSON.stringify(form) !== stored.value))

const values = computed(() =>
  ready.value
    ? [
        { label: t('Largest file'), value: form.size },
        { label: t('Allowed file types'), value: form.types.join(', ') },
        { label: t('Require alt text on images'), value: yesNo(t, form.requireAlt) },
      ]
    : [],
)

const known = computed(() => limit.value.allowedTypes.map(typeName))
const unknownType = (name: string) => t('{name} cannot be uploaded here. Choose from {types}.', { name, types: known.value.join(', ') })
/** The types as they are named here, however they were typed. */
function setTypes(typed: string[]) {
  form.types = [...new Set(typed.map((x) => typeName(typeNamed(x, limit.value.allowedTypes) ?? x)))]
  errors.types = ''
}

async function save() {
  const maxBytes = parseSize(form.size)
  errors.size = !maxBytes ? t('Write a size, such as 50 MB') : maxBytes > limit.value.maxBytes ? t('At most {max} on this installation', { max: inWords(limit.value.maxBytes) }) : ''
  errors.types = unfinished.value.trim() ? unknownType(unfinished.value.trim()) : form.types.length ? '' : t('Allow at least one type of file')
  if (errors.size || errors.types) return false
  show(await api.setMediaRules({ maxBytes: maxBytes!, allowedTypes: form.types.map((x) => typeNamed(x, limit.value.allowedTypes)!), requireAlt: form.requireAlt }))
  return true
}
</script>

<template>
  <SettingsPage page="media" :title="t('Media')" :lede="t('For new files. Those in Media stay, and are marked when they break a rule')" :dirty="dirty" :problem="problem" :values="values" :save="save">
    <GTInput v-model="form.size" name="largest-file" :label="t('Largest file')" :help-text="ready ? t('At most {max} on this installation', { max: inWords(limit.maxBytes) }) : ''" :error-text="errors.size" :disabled="!ready" autocomplete="off" block @update:model-value="errors.size = ''" />
    <GTTagInput
      :model-value="form.types"
      v-model:text="unfinished"
      v-bind="tagTexts(t)"
      :separator="/[,;\s]+/"
      :validate="(x: string) => (typeNamed(x, limit.allowedTypes) ? undefined : unknownType(x))"
      :suggestions="known.filter((x) => !form.types.includes(x)).map((x) => ({ value: x, label: x }))"
      name="file-types"
      :label="t('Allowed file types')"
      :help-text="t('File types with commas between, such as jpg, png, pdf.')"
      :error-text="errors.types"
      :disabled="!ready"
      @update:model-value="setTypes"
    />
    <GTCheckbox v-model="form.requireAlt" name="require-alt" :label="t('Require alt text on images')" :help-text="t('An image without it cannot be added to a page. One that is there already gives a warning when the page is published.')" :disabled="!ready" />
  </SettingsPage>
</template>
