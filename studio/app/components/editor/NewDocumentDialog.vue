<script setup lang="ts">
// "New document" (US-R111): a title, a content type and the folder it goes in.
// The server makes the address from the title and the folder. The only way to make a document, opened from the page
// tree, the New menu, ⌘K and Content. A type with one document of its own is
// not here: that is made in Global settings.
import { GTAlert, GTButton, GTInput, GTModal, GTSelect, GTSpinner } from '@grundtone/vue'
import { mayLeavePage, stayOnPage } from '~/composables/useLeaveGuard'
import FolderField from '~/components/editor/FolderField.vue'
import { useNewPageFolder, usePagesChanged } from '~/composables/usePageActions'
import { tabLabel } from '~/utils/names'
import { errorText } from '~/utils/errorText'
import { atLeast } from '~/utils/workspace'

const { t } = useT()
const shell = useShell()
const ws = useWorkspace()
const changed = usePagesChanged()

const open = computed(() => shell.dialog.value === 'new-document')
/** null while they are read. */
const types = ref<string[] | null>(null)
const noTypes = computed(() => types.value?.length === 0)
const canAddTypes = computed(() => !ws.role.value || atLeast(ws.role.value, 'admin'))
const options = computed(() => (types.value ?? []).map((v) => ({ value: v, label: tabLabel(v) })))
const title = ref('')
const type = ref('')
const { target } = useNewPageFolder()
const folder = ref<string | null>(null)
const busy = ref(false)
const error = ref('')
const unread = ref(false)

async function readTypes() {
  types.value = null
  unread.value = false
  try {
    const api = useResonans()
    // The project's default type is chosen, and can be changed (US-R310).
    const [{ docTypes }, settings] = await Promise.all([api.schema(), api.documentSettings().catch(() => null)])
    types.value = docTypes.filter((d) => !d.singleton).map((d) => d.type)
    type.value = types.value.length === 1 ? types.value[0]! : (types.value.find((x) => x === settings?.defaultType) ?? '')
  } catch {
    unread.value = true
  }
}
watch(open, (o) => {
  if (!o) return
  title.value = type.value = error.value = ''
  folder.value = target.value
  void readTypes()
}, { immediate: true })

function close() {
  if (!busy.value) shell.dialog.value = null
}

const ready = computed(() => !!title.value.trim() && !!type.value)
async function create() {
  if (!ready.value || busy.value) return
  // Asked before anything is made: "Stay" then leaves everything as it was.
  if (!(await mayLeavePage())) return
  busy.value = true
  error.value = ''
  try {
    const d = await useResonans().createDocument({ type: type.value, title: title.value.trim(), folderId: folder.value })
    track('document.created', { type: d.type })
    shell.dialog.value = null
    changed.value++
    await navigateTo(`/${d.type}/${d.id}`)
  } catch (e) {
    stayOnPage()
    error.value = t('Could not create: {message}', { message: errorText(t, e) })
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <GTModal :open="open" :title="t('New document')" @update:open="(v: boolean) => !v && close()">
    <GTAlert v-if="unread" variant="error" role="alert">
      {{ t('Could not load the content types') }}
      <GTButton variant="link" size="sm" @click="readTypes">{{ t('Retry') }}</GTButton>
    </GTAlert>
    <template v-else-if="noTypes">
      <p class="nd__text">{{ t('This project has no content types yet') }}</p>
      <p class="nd__text">{{ canAddTypes ? t('Add a content type in Components first.') : t('Ask an administrator of the project to add one.') }}</p>
    </template>
    <form v-else id="new-document" class="nd" novalidate @submit.prevent="create">
      <GTInput v-model="title" :label="t('Title')" required block autocomplete="off" />
      <GTSpinner v-if="!types" size="sm" :aria-label="t('Loading…')" />
      <GTSelect v-else v-model="type" :label="t('Content type')" :placeholder="t('Choose a type')" required :options="options" />
      <FolderField v-model="folder" :label="t('Folder')" />
      <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" :disabled="busy" @click="close">{{ t('Cancel') }}</GTButton>
      <GTButton v-if="noTypes && canAddTypes" variant="primary" size="sm" @click="close(), shell.openSection('components')">{{ t('Open Components') }}</GTButton>
      <GTButton v-else-if="!noTypes" variant="primary" size="sm" type="submit" form="new-document" :loading="busy" :disabled="!ready">{{ t('Create') }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.nd { display: flex; flex-direction: column; gap: 16px; }
.nd__text { margin: 0 0 8px; }
</style>
