<script setup lang="ts">
// The Bin (US-R125): what was deleted, newest first, with Restore and, for a
// Publisher, Delete for good. The one Bin for pages, opened from the page tree
// and from Content.
import { GTAlert, GTButton, GTEmptyState, GTIcon, GTModal, GTSpinner } from '@grundtone/vue'
import { usePageActions, usePageRights, usePagesChanged, type PageRef } from '~/composables/usePageActions'
import type { Document } from '~/composables/useResonans'
import { typeIcon } from '~/utils/editor/contentType'
import { documentTitle } from '~/utils/fieldLayout'
import { tabLabel } from '~/utils/names'

const { t, dateTime } = useT()
const shell = useShell()
const { info, load: readInstallation } = useInstallation()
const { canEdit, canPublish } = usePageRights()
const { question, restore } = usePageActions()
const changed = usePagesChanged()

const open = computed(() => shell.dialog.value === 'bin')
/** null until they are read; then the list stays while it is read again. */
const items = ref<Document[] | null>(null)
const failed = ref(false)
const restoring = ref('')

async function load() {
  failed.value = false
  try {
    const api = useResonans()
    const [found, { docTypes }] = await Promise.all([api.listDeletedDocuments(), api.schema()])
    const fields = new Map(docTypes.map((d) => [d.type, d.fields]))
    items.value = found
      .map((d) => ({ ...d, title: documentTitle(d, fields.get(d.type)) || t('Untitled') }))
      .sort((a, b) => (b.deletedAt ?? '').localeCompare(a.deletedAt ?? ''))
  } catch {
    failed.value = true
  }
}
watch(open, (o) => {
  if (!o) return
  items.value = null
  void readInstallation()
  void load()
}, { immediate: true })
watch(changed, () => open.value && load())

/** How long what is here stays; nothing until it is known. */
const stays = computed(() => {
  const days = info.value?.binRetentionDays
  if (days === undefined) return ''
  return days ? t('Pages here are deleted for good after {days} days.', { days }) : t('Pages stay here until someone deletes them for good.')
})
const pageOf = (d: Document): PageRef => ({ id: d.id, type: d.type, title: d.title, slug: d.slug, status: d.status })
async function bringBack(d: Document) {
  if (restoring.value) return
  restoring.value = d.id
  await restore(pageOf(d))
  restoring.value = ''
}
</script>

<template>
  <GTModal :open="open" :title="t('Bin')" size="lg" @update:open="(v: boolean) => !v && (shell.dialog.value = null)">
    <GTAlert v-if="failed" variant="error" role="alert">
      {{ t('Could not load the Bin') }}
      <GTButton variant="link" size="sm" @click="load">{{ t('Retry') }}</GTButton>
    </GTAlert>
    <GTSpinner v-else-if="!items" size="sm" :aria-label="t('Loading…')" />
    <GTEmptyState v-else-if="!items.length" :heading-level="3" :title="t('The Bin is empty')" />
    <ul v-else class="bin">
      <li v-for="d in items" :key="d.id" class="bin__row">
        <GTIcon :name="typeIcon(d.type)" size="sm" />
        <div class="bin__what">
          <strong class="bin__title">{{ d.title }}</strong>
          <span class="bin__meta">{{ tabLabel(d.type) }} · {{ t('Deleted {date}', { date: dateTime(d.deletedAt) }) }}</span>
        </div>
        <template v-if="canEdit">
          <GTButton variant="outlined" size="sm" :loading="restoring === d.id" :aria-label="t('Restore {name}', { name: d.title })" @click="bringBack(d)">{{ t('Restore') }}</GTButton>
          <GTButton v-if="canPublish" variant="negative" size="sm" :aria-label="t('Delete for good: {name}', { name: d.title })" @click="question = { ask: 'purge', page: pageOf(d) }">{{ t('Delete for good') }}</GTButton>
        </template>
      </li>
    </ul>
    <p v-if="stays" class="bin__stays">{{ stays }}</p>
    <template #footer>
      <GTButton variant="secondary" size="sm" @click="shell.dialog.value = null">{{ t('Close') }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.bin { list-style: none; margin: 0; padding: 0; }
.bin__row { display: flex; align-items: center; gap: 12px; min-height: 56px; border-bottom: 1px solid var(--rz-border); }
.bin__what { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.bin__title { font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bin__meta, .bin__stays { font-size: 12px; color: var(--rz-text-muted); }
.bin__stays { margin: 16px 0 0; }
</style>
