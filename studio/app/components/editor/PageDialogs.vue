<script setup lang="ts">
// The questions a page's menu and the Bin ask (US-R125, US-R126). One of each
// for the whole Studio, so they are the same wherever they are asked from.
import { GTAlert, GTButton, GTInput, GTModal } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import FolderField from '~/components/editor/FolderField.vue'
import { splitSlug } from '~/utils/editor/folders'
import { usePageActions, type PageQuestion } from '~/composables/usePageActions'

const { t } = useT()
const { question, rename, move, moveToBin, restore, purge, why, hasUnsaved } = usePageActions()

const busy = ref(false)
const error = ref('')
const text = ref('')
/** The folder of the address that is chosen when a page is restored. */
const within = ref('')
const folder = ref<string | null>(null)
// What was asked stays while the answered dialog goes away.
const asked = ref<PageQuestion | null>(null)
watch(question, (q) => {
  if (!q) return
  asked.value = q
  error.value = q.ask === 'slug' && q.again ? q.why : ''
  const free = splitSlug(q.ask === 'slug' ? q.free : '')
  within.value = free.folder && `${free.folder}/`
  text.value = q.ask === 'slug' ? free.last : q.page.title
  folder.value = q.page.folderId ?? null
})
const is = (ask: PageQuestion['ask']) => question.value?.ask === ask
const title = computed(() => asked.value?.page.title || t('Untitled'))
function close() {
  if (!busy.value) question.value = null
}

/** Runs the answer; what goes wrong is said in the dialog, which stays. */
async function answer(fn: (q: PageQuestion) => Promise<unknown>) {
  const q = question.value
  if (!q || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await fn(q)
    // A refused slug has asked again by now.
    if (question.value === q) question.value = null
  } catch (e) {
    error.value = why(e)
  } finally {
    busy.value = false
  }
}
const submit = () =>
  text.value.trim() &&
  answer((q) => (q.ask === 'slug' ? restore(q.page, { slug: within.value + text.value.trim(), thenOpen: q.thenOpen }) : rename(q.page, text.value.trim())))
</script>

<template>
  <GTModal :open="is('rename')" :title="t('Rename')" size="sm" @update:open="(v: boolean) => !v && close()">
    <form id="page-rename" class="pd" novalidate @submit.prevent="submit">
      <GTInput v-model="text" :label="t('Title')" :help-text="t('The address of the page stays the same.')" required block autocomplete="off" />
      <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" :disabled="busy" @click="close">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" size="sm" type="submit" form="page-rename" :loading="busy" :disabled="!text.trim()">{{ t('Rename') }}</GTButton>
    </template>
  </GTModal>

  <GTModal :open="is('move')" :title="t('Move {title}', { title })" size="sm" @update:open="(v: boolean) => !v && close()">
    <form id="page-move" class="pd" novalidate @submit.prevent="answer((q) => move(q.page, folder))">
      <FolderField v-model="folder" :label="t('Folder')" :help-text="t('The address follows the folder. Visitors get the new one when the page is published.')" />
      <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" :disabled="busy" @click="close">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" size="sm" type="submit" form="page-move" :loading="busy" :disabled="folder === (asked?.page.folderId ?? null)">{{ t('Move') }}</GTButton>
    </template>
  </GTModal>

  <GTModal :open="is('slug')" :title="t('Restore {name}', { name: title })" size="sm" @update:open="(v: boolean) => !v && close()">
    <form id="page-slug" class="pd" novalidate @submit.prevent="submit">
      <p class="pd__text">{{ asked?.ask === 'slug' && !asked.again ? `${asked.why}.` : '' }} {{ t('Choose a new address.') }}</p>
      <GTInput v-model="text" :label="t('Slug')" :prefix="within || undefined" :help-text="within ? t('In the folder {path}', { path: within }) : t('Lowercase letters, digits, underscores and hyphens')" :error-text="error" required block autocomplete="off" />
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" :disabled="busy" @click="close">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" size="sm" type="submit" form="page-slug" :loading="busy" :disabled="!text.trim()">{{ t('Restore') }}</GTButton>
    </template>
  </GTModal>

  <ConfirmDialog
    action="move_to_bin"
    :open="is('bin')"
    :title="t('Move {title} to the Bin?', { title })"
    :confirm-label="t('Move to Bin')"
    :cancel-label="t('Cancel')"
    destructive
    :loading="busy"
    @update:open="(v: boolean) => !v && close()"
    @confirm="answer((q) => moveToBin(q.page))"
  >
    <p v-if="asked?.page.status !== 'draft'" class="pd__text">{{ t('It leaves your site at once. You can restore it from the Bin, as a draft.') }}</p>
    <p v-else class="pd__text">{{ t('You can restore it from the Bin.') }}</p>
    <p v-if="asked && hasUnsaved(asked.page)" class="pd__text">{{ t('Your unsaved changes will be lost.') }}</p>
    <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
  </ConfirmDialog>

  <ConfirmDialog
    action="delete_for_good"
    :open="is('purge')"
    :title="t('Delete {title} for good?', { title })"
    :confirm-label="t('Delete for good')"
    :cancel-label="t('Cancel')"
    destructive
    :loading="busy"
    @update:open="(v: boolean) => !v && close()"
    @confirm="answer((q) => purge(q.page))"
  >
    <p class="pd__text">{{ t('This cannot be undone.') }}</p>
    <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
  </ConfirmDialog>
</template>

<style scoped>
.pd { display: flex; flex-direction: column; gap: 16px; }
.pd__text { margin: 0 0 8px; }
</style>
