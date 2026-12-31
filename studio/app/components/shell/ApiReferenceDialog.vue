<script setup lang="ts">
// The API reference for the open project (US-R161): its id to copy, an
// example call to the delivery API, and the full reference.
import { GTButton, GTCodeBlock, GTModal } from '@grundtone/vue'
import type { ExamplePage } from '~/utils/gettingStarted'
import { apiExample, apiReferenceUrl, installationUrl } from '~/utils/shell'

const { t } = useT()
const shell = useShell()
const ws = useWorkspace()
const installation = useInstallation()

const open = computed(() => shell.dialog.value === 'api' && !!ws.project.value)
const projectId = computed(() => ws.project.value?.id ?? '')

// The page of the example is asked for each time: what is published changes.
const api = useResonans()
const found = shallowRef<ExamplePage | null>(null)
const failed = ref(false)
watch(open, async (now) => {
  if (!now) return
  found.value = null
  failed.value = false
  const asked = projectId.value
  try {
    const answer = await api.examplePage()
    if (projectId.value === asked) found.value = answer
  } catch {
    failed.value = true
  }
}, { immediate: true })
const example = computed(() => (installation.info.value && found.value ? apiExample(installationUrl(installation.info.value), found.value) : ''))
const exampleOf = computed(() => {
  const page = found.value?.page
  return page && page.slug !== 'home' ? t('Example: {title}', { title: page.title || page.slug }) : t('Example: the home page')
})
const reference = computed(() => apiReferenceUrl(installation.info.value))
const close = () => (shell.dialog.value = null)
</script>

<template>
  <GTModal :open="open" :title="t('API reference')" @update:open="(v: boolean) => !v && close()">
    <p class="rz-api__lead">
      {{ t('Delivery API for {project}. Read-only, with a key from Project settings.', { project: ws.project.value?.name || '' }) }}
    </p>
    <GTCodeBlock :code="projectId" :label="t('Project id')" copyable :copy-label="t('Copy')" :copied-label="t('Copied')" :failed-text="t('Could not copy')" />
    <GTCodeBlock
      v-if="example"
      class="rz-api__example"
      :code="example"
      language="bash"
      :label="exampleOf"
      copyable
      :copy-label="t('Copy')"
      :copied-label="t('Copied')"
      :failed-text="t('Could not copy')"
    />
    <p v-if="found && !found.page" class="rz-api__note">{{ t('Nothing is published yet, so this answers 404 until you publish a page with the slug home.') }}</p>
    <p v-if="installation.failed.value || failed" class="rz-api__lead">{{ t('The example is not available right now.') }}</p>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="close">{{ t('Close') }}</GTButton>
      <GTButton v-if="installation.info.value" as="a" :href="reference" target="_blank" rel="noopener noreferrer" variant="primary" size="sm">
        {{ t('Full reference') }}
      </GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.rz-api__lead {
  margin: 0 0 16px;
  color: var(--rz-text-muted);
}
.rz-api__note {
  margin: 8px 0 0;
  color: var(--rz-text-muted);
}
.rz-api__example {
  margin-top: 16px;
}
</style>
