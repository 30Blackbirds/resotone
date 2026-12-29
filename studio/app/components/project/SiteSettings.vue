<script setup lang="ts">
// The page the project opens on and its languages (US-R041, US-R043). The page
// is kept by its id, so a new address does not lose it. In the bin it counts
// as not chosen, and counts again once it is restored.
import { GTAlert, GTButton, GTSelect, GTStack } from '@grundtone/vue'
import { useContentLanguages } from '~/composables/useContentLanguages'
import LanguagesField from '~/components/project/LanguagesField.vue'
import type { HomePage } from '~/composables/useResonans'
import type { TreeItem } from '~/utils/editor/types'
import { errorText } from '~/utils/errorText'
import { fieldRefusal } from '~/utils/projects'
import { atLeast } from '~/utils/workspace'

const { t } = useT()
const ws = useWorkspace()
const api = useResonans()
const canChange = computed(() => !ws.role.value || atLeast(ws.role.value, 'developer'))

const home = ref<HomePage | null>(null)
const page = ref('')
const locales = ref<string[]>([])
let savedLocales: string[] = []
const { own: inUse } = useContentLanguages()
/** Typed in Languages and not a language code yet. */
const unfinished = ref('')
const pages = shallowRef<TreeItem[]>([])
const errors = reactive({ home: '', locales: '', other: '' })
const note = ref('')
const busy = ref(false)

/** The chosen page cannot be opened now: it is in the bin, or gone for good. */
const missing = computed(() => !!home.value?.documentId && home.value.source !== 'setting')
const options = computed(() => {
  const list = pages.value.map((p) => ({ value: p.id, label: p.title || p.slug }))
  if (page.value && !list.some((o) => o.value === page.value)) {
    list.unshift({ value: page.value, label: home.value?.document?.id === page.value ? home.value.document.title : t('A page that is not available') })
  }
  return [{ value: '', label: t('The page with the address "home"') }, ...list]
})

function show(h: HomePage) {
  home.value = h
  page.value = h.documentId ?? ''
}
function showLocales(list: string[]) {
  // The editor under this window offers the same list.
  locales.value = savedLocales = inUse.value = list
}

onMounted(async () => {
  try {
    const [h, l, all] = await Promise.all([api.homePage(), api.locales(), api.editor.tree().catch(() => [])])
    pages.value = all
    show(h)
    showLocales(l)
  } catch (e) {
    errors.other = errorText(t, e)
  }
})

async function save() {
  if (unfinished.value.trim()) return // the field says why
  busy.value = true
  Object.assign(errors, { home: '', locales: '', other: '' })
  note.value = ''
  try {
    if (page.value !== (home.value?.documentId ?? '')) show(await api.setHomePage(page.value || null))
    if (locales.value.join() !== savedLocales.join()) showLocales(await api.setLocales(locales.value))
    note.value = t('Saved')
  } catch (e) {
    const why = fieldRefusal(t, e)
    if (why?.field === 'home' || why?.field === 'locales') errors[why.field] = why.text
    else errors.other = errorText(t, e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="ps" :aria-label="t('The site')">
    <h2 class="ps__h">{{ t('The site') }}</h2>
    <GTStack as="form" gap="md" novalidate @submit.prevent="save">
      <GTAlert v-if="errors.other" variant="error" role="alert">{{ errors.other }}</GTAlert>
      <GTSelect
        v-model="page"
        placeholder=""
        name="home-page"
        :label="t('Home page')"
        :help-text="t('The project opens on this page in the editor.')"
        :error-text="errors.home"
        :options="options"
        :disabled="!canChange || !home"
      />
      <GTAlert v-if="missing" variant="warning">
        {{ home?.document
          ? t('The page you chose is in the bin or deleted, so the project opens on "{title}". Restore the page, or choose another.', { title: home.document.title })
          : t('The page you chose is in the bin or deleted, so the project opens on the list of content. Restore the page, or choose another.') }}
      </GTAlert>
      <LanguagesField v-model="locales" v-model:text="unfinished" :error-text="errors.locales" :disabled="!canChange || !home" />
      <div v-if="canChange" class="ps__save">
        <GTButton type="submit" variant="primary" :loading="busy" :disabled="!home">{{ t('Save') }}</GTButton>
        <span role="status" class="rz-field__hint">{{ note }}</span>
      </div>
    </GTStack>
  </section>
</template>

<style scoped>
.ps {
  margin-top: 32px;
}
.ps__h {
  margin: 0 0 12px;
  font-size: 18px;
}
.ps__save {
  display: flex;
  align-items: center;
  gap: 10px;
}
</style>
