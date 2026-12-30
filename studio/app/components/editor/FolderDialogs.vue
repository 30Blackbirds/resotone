<script setup lang="ts">
// The questions about a folder of pages (US-R110, US-R126): its name, and
// whether it is deleted. A folder that holds anything cannot be, and this says
// what it holds.
import { GTAlert, GTButton, GTInput, GTModal } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import { useFolderActions, type FolderQuestion } from '~/composables/useFolderActions'
import { usePageFolders } from '~/composables/usePageFolders'
import { apiError } from '~/utils/editor/errors'
import { fullName, publishedBelow } from '~/utils/editor/folders'

const { t } = useT()
const { folders } = usePageFolders()
const { question, create, rename, remove, why } = useFolderActions()

const busy = ref(false)
const error = ref('')
const name = ref('')
/** What the folder holds, when that keeps it from being deleted. */
const held = ref<{ pages: number; folders: number } | null>(null)
// What was asked stays while the answered dialog goes away.
const asked = ref<FolderQuestion | null>(null)
watch(question, (q) => {
  if (!q) return
  asked.value = q
  error.value = ''
  name.value = q.ask === 'rename' ? q.folder.name : ''
  const holds = { pages: q.folder?.pages ?? 0, folders: folders.value.filter((f) => f.parentId === q.folder?.id).length }
  held.value = q.ask === 'delete' && holds.pages + holds.folders ? holds : null
})
const renames = computed(() => asked.value?.ask === 'rename')
const where = computed(() => (asked.value?.folder ? t('In the folder {path}', { path: fullName(folders.value, asked.value.folder) }) : ''))
const keeping = computed(() => (asked.value?.folder ? publishedBelow(folders.value, asked.value.folder) : 0))
function close() {
  if (!busy.value) question.value = null
}

/** Runs the answer; what goes wrong is said in the dialog, which stays. */
async function answer(fn: (q: FolderQuestion) => Promise<unknown>) {
  const q = question.value
  if (!q || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await fn(q)
    question.value = null
  } catch (e) {
    const { code, data } = apiError(e)
    // Someone put a page in it meanwhile.
    if (code === 'folder_not_empty') held.value = { pages: Number(data.pages), folders: Number(data.folders) }
    else error.value = why(e)
  } finally {
    busy.value = false
  }
}
const submit = () => name.value.trim() && answer((q) => (q.ask === 'new' ? create(name.value.trim(), q.folder) : rename(q.folder, name.value.trim())))
</script>

<template>
  <GTModal :open="question?.ask === 'new' || question?.ask === 'rename'" :title="renames ? t('Rename the folder') : t('New folder')" size="sm" @update:open="(v: boolean) => !v && close()">
    <form id="page-folder" class="fd" novalidate @submit.prevent="submit">
      <GTInput v-model="name" :label="t('Folder name')" :help-text="renames ? t('The addresses of the pages in it follow the name.') : where" :maxlength="80" required block autocomplete="off" />
      <GTAlert v-if="renames && keeping" variant="info">{{ t('Published pages that keep their old address until they are published again: {n}', { n: keeping }) }}</GTAlert>
      <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" :disabled="busy" @click="close">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" size="sm" type="submit" form="page-folder" :loading="busy" :disabled="!name.trim()">{{ renames ? t('Rename') : t('Create') }}</GTButton>
    </template>
  </GTModal>

  <GTModal :open="question?.ask === 'delete' && !!held" :title="t('{name} cannot be deleted', { name: asked?.folder?.name ?? '' })" size="sm" @update:open="(v: boolean) => !v && close()">
    <p class="fd__text">{{ t('Pages in it: {pages}. Folders in it: {folders}.', { pages: held?.pages ?? 0, folders: held?.folders ?? 0 }) }}</p>
    <p class="fd__text">{{ t('Only an empty folder can be deleted. Move what is in it first.') }}</p>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="close">{{ t('Close') }}</GTButton>
    </template>
  </GTModal>

  <ConfirmDialog
    action="delete_folder"
    :open="question?.ask === 'delete' && !held"
    :title="t('Delete the folder {name}?', { name: asked?.folder?.name ?? '' })"
    :confirm-label="t('Delete')"
    :cancel-label="t('Cancel')"
    destructive
    :loading="busy"
    @update:open="(v: boolean) => !v && close()"
    @confirm="answer((q) => remove(q.folder!))"
  >
    <p class="fd__text">{{ t('It is empty. A page in the Bin that was in it comes back without a folder.') }}</p>
    <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
  </ConfirmDialog>
</template>

<style scoped>
.fd { display: flex; flex-direction: column; gap: 16px; }
.fd__text { margin: 0 0 8px; }
</style>
