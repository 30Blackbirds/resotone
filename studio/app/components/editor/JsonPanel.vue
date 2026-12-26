<script setup lang="ts">
// The JSON view (US-R137): what the delivery API returns for this page, as the
// draft or as published, in one language. Copy and download.
import { GTButton, GTCodeBlock, GTSpinner, GTTabs } from '@grundtone/vue'
import { download, fileName, pretty } from '~/utils/editor/json'
import { apiError } from '~/utils/editor/errors'

const props = defineProps<{ documentId: string; slug: string; locale: string; version: number }>()
const { t } = useT()
const { editor } = useResonans()

const state = ref<'draft' | 'published'>('draft')
const value = ref<Record<string, unknown> | null>(null)
const message = ref('')
const loading = ref(false)

async function load() {
  loading.value = true
  message.value = ''
  value.value = null
  try {
    value.value = await editor.json(props.documentId, state.value, props.locale)
  } catch (e) {
    const err = apiError(e)
    message.value = err.code === 'not_published' ? t('Not published yet') : t('Could not load the JSON')
  } finally {
    loading.value = false
  }
}
watch(() => [props.documentId, props.locale, props.version, state.value], load, { immediate: true })

const tabs = computed(() => [
  { id: 'draft', label: t('Draft') },
  { id: 'published', label: t('Published') },
])
</script>

<template>
  <section class="jp" :aria-label="t('JSON')">
    <GTTabs v-model="state" :tabs="tabs" variant="segment" :aria-label="t('Which version')" />
    <GTSpinner v-if="loading" size="sm" :aria-label="t('Loading…')" />
    <p v-else-if="message" class="jp__empty">{{ message }}</p>
    <template v-else-if="value">
      <GTCodeBlock :code="pretty(value)" language="json" copyable :copy-label="t('Copy')" :copied-label="t('Copied')" :failed-text="t('Could not copy')" />
      <GTButton variant="outlined" size="sm" @click="download(fileName(slug, state, locale), value)">{{ t('Download') }}</GTButton>
    </template>
  </section>
</template>

<style scoped>
.jp { display: flex; flex-direction: column; gap: 8px; }
.jp__empty { color: var(--rz-text-muted); }
</style>
