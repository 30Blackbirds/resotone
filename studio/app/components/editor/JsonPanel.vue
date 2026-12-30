<script setup lang="ts">
// The JSON view (US-R138): what the delivery API returns for this page, as the
// draft or as published, in one language. Copy and download.
import { GTButton, GTCodeBlock, GTIcon, GTSpinner, GTTabPanel, GTTabs, useToast } from '@grundtone/vue'
import SaidText from '~/components/SaidText.vue'
import { download, fileName, ordered, pretty } from '~/utils/editor/json'
import { apiError } from '~/utils/editor/errors'

const props = defineProps<{ documentId: string; slug: string; locale: string; version: number }>()
const { t } = useT()
const { editor } = useResonans()
const toast = useToast()

const state = ref<'draft' | 'published'>('draft')
const value = ref<Record<string, unknown> | null>(null)
const message = ref('')
const loading = ref(false)
/** What is published may still have the address it had then. */
const address = computed(() => String(value.value?.slug ?? props.slug))

async function load() {
  loading.value = true
  message.value = ''
  value.value = null
  try {
    value.value = ordered(await editor.json(props.documentId, state.value, props.locale))
  } catch (e) {
    const err = apiError(e)
    message.value = err.code === 'not_published' ? t('Not published yet') : t('Could not load the JSON')
  } finally {
    loading.value = false
  }
}
watch(() => [props.documentId, props.locale, props.version, state.value], load, { immediate: true })
watch(state, (now) => track('document.json_viewed', { state: now }), { immediate: true })

async function copy() {
  try {
    await navigator.clipboard.writeText(pretty(value.value))
    toast.success(t('Copied'))
  } catch {
    toast.error(t('Could not copy'))
  }
}
function save() {
  const file = fileName(address.value, props.locale, state.value)
  download(file, value.value)
  track('document.json_downloaded', { state: state.value })
  toast.success(t('Downloaded {file}', { file }))
}

const tabs = computed(() => [
  { id: 'draft', label: t('Draft') },
  { id: 'published', label: t('Published') },
])
</script>

<template>
  <section class="jp" :aria-label="t('JSON')">
    <header class="jp__head">
      <h2 class="rz-panel-title">{{ t('JSON') }}</h2>
      <GTButton variant="outlined" size="sm" :disabled="!value" @click="copy"><GTIcon name="copy" size="sm" aria-hidden="true" />{{ t('Copy') }}</GTButton>
      <GTButton variant="outlined" size="sm" :disabled="!value" @click="save"><GTIcon name="download" size="sm" aria-hidden="true" />{{ t('Download') }}</GTButton>
    </header>
    <GTTabs v-model="state" :tabs="tabs" variant="segment" :aria-label="t('Which version')">
      <GTTabPanel v-for="tab in tabs" :id="tab.id" :key="tab.id">
        <GTSpinner v-if="loading" size="sm" :aria-label="t('Loading…')" />
        <p v-else-if="message" class="jp__empty">{{ message }}</p>
        <template v-else-if="value">
          <GTCodeBlock :code="pretty(value)" :copyable="false" />
          <p class="jp__note">
            <GTIcon name="info-circle" size="sm" aria-hidden="true" />
            <span><SaidText :text="t('The same JSON the delivery API returns for {slug}, locale {locale}', { slug: '{slug}', locale })"><template #slug><code>/{{ address }}</code></template></SaidText></span>
          </p>
        </template>
      </GTTabPanel>
    </GTTabs>
  </section>
</template>

<style scoped>
.jp { display: flex; flex-direction: column; gap: 8px; }
.jp__head { display: flex; align-items: center; gap: 8px; }
.jp__head h2 { flex: 1; }
.jp__empty { margin: 0; color: var(--rz-text-muted); }
.jp__note { display: flex; gap: 8px; margin: 12px 0 0; font-size: 13px; color: var(--rz-text-muted); }
/* Long JSON scrolls in its own box, so Copy, Download and the note stay near. */
.jp :deep(.gt-code-block__pre) { max-height: calc(100vh - 260px); overflow: auto; }
</style>
