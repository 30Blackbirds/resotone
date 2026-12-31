<script setup lang="ts">
// Content: the COMBINED document list. Content types are not nav items; they are a
// COLUMN here and a CHOICE when creating. Lists all active types with search, type
// chips and a status filter, most recently updated first.
import { GTButton, GTEmptyState, GTIcon } from '@grundtone/vue'
import { usePageRights, usePagesChanged } from '~/composables/usePageActions'
import type { Document } from '~/composables/useResonans'
import { tabLabel } from '~/utils/names'
import { documentTitle } from '~/utils/fieldLayout'

definePageMeta({ alias: '/content/new' })

const { t, dateTime } = useT()
const { schema, listDocuments } = useResonans()
const { activeId } = useSpaces()
const cfgPub = useRuntimeConfig().public
// With no space context (no active space and no dev tenant) the API would answer
// 403, so send the user to the Spaces landing page instead.
if (!activeId.value && !(cfgPub.devTenant as string)) {
  navigateTo('/')
}

const { data, pending, refresh } = await useAsyncData('content-all', async () => {
  const sch = await schema()
  const types = sch.docTypes.map((d) => d.type)
  const fields = new Map(sch.docTypes.map((d) => [d.type, d.fields]))
  const perType = await Promise.all(types.map(async (ty) => await listDocuments(ty).catch(() => [] as Document[])))
  // Named by the type's title field when it has one (US-R240).
  return { types, docs: perType.flat().map((d) => ({ ...d, title: documentTitle(d, fields.get(d.type)) })) }
})
// Something came out of the Bin, or went into it.
watch(usePagesChanged(), () => refresh())
// Another project was opened from this page, and it opens here too. After the
// render: this page is gone by then when something else is shown in its place.
watch(activeId, () => refresh(), { flush: 'post' })

// One dialog makes documents and one window is the Bin, for all of Studio
// (US-R111, US-R125). The address /content/new, which was a page, opens the first.
const { canEdit } = usePageRights()
const shell = useShell()
const route = useRoute()
onMounted(() => {
  if (route.path !== '/content/new') return
  if (canEdit.value) shell.openDialog('new-document')
  void navigateTo('/content', { replace: true })
})

const q = ref('')
const typeFilter = ref<string>('')
const statusFilter = ref<string>('')

const rows = computed(() => {
  let list = data.value?.docs || []
  if (typeFilter.value) list = list.filter((d) => d.type === typeFilter.value)
  if (statusFilter.value) list = list.filter((d) => d.status === statusFilter.value)
  const needle = q.value.trim().toLowerCase()
  if (needle) list = list.filter((d) => d.title.toLowerCase().includes(needle) || d.slug.includes(needle))
  return [...list].sort((a, b) => (b.updatedAt || '').localeCompare(a.updatedAt || ''))
})

function fmt(iso?: string) {
  return dateTime(iso) || '—'
}
</script>

<template>
  <div style="max-width: 980px">
    <div class="ct__head">
      <h1>{{ t('Content') }}</h1>
      <div v-if="canEdit" class="ct__actions">
        <GTButton variant="secondary" size="sm" @click="shell.openDialog('bin')"><GTIcon name="trash" size="sm" /> {{ t('Bin') }}</GTButton>
        <GTButton variant="primary" size="sm" @click="shell.openDialog('new-document')"><GTIcon name="plus" size="sm" /> {{ t('New document') }}</GTButton>
      </div>
    </div>

    <div class="ct__tools">
      <input v-model="q" class="rz-input" :placeholder="t('Search content…')" style="flex: 1; min-width: 180px" />
      <select v-model="typeFilter" :aria-label="t('Type')" class="rz-input" style="width: 170px">
        <option value="">{{ t('All types') }}</option>
        <option v-for="t in data?.types || []" :key="t" :value="t">{{ tabLabel(t) }}</option>
      </select>
      <select v-model="statusFilter" :aria-label="t('Status')" class="rz-input" style="width: 150px">
        <option value="">{{ t('All statuses') }}</option>
        <option value="published">{{ t('Published') }}</option>
        <option value="draft">{{ t('Draft') }}</option>
      </select>
    </div>

    <div class="ct__cols">
      <span style="flex: 1">{{ t('Name') }}</span>
      <span style="width: 110px">{{ t('Type') }}</span>
      <span style="width: 90px">{{ t('Status') }}</span>
      <span style="width: 130px; text-align: right">{{ t('Last updated') }}</span>
    </div>

    <p v-if="pending" class="rz-field__hint">{{ t('Fetching…') }}</p>
    <!-- A project with no home page opens here (US-R041). -->
    <GTEmptyState
      v-else-if="data && !data.docs.length"
      :heading-level="2"
      :title="t('No content yet')"
      :text="t('Create the first document. The project then opens on the page whose address is home, or on the one chosen in Settings.')"
    >
      <GTButton v-if="canEdit" variant="primary" @click="shell.openDialog('new-document')">{{ t('New document') }}</GTButton>
      <GTButton variant="secondary" @click="shell.openSection('start')">{{ t('Getting started') }}</GTButton>
    </GTEmptyState>
    <p v-else-if="!rows.length" class="rz-field__hint" style="padding: 18px 0">{{ t('No content matches the filters.') }}</p>

    <NuxtLink v-for="d in rows" :key="d.id" :to="`/${d.type}/${d.id}`" class="ct__row">
      <span class="ct__name">
        <strong>{{ d.title }}</strong>
        <em>{{ d.slug }}</em>
      </span>
      <span style="width: 110px"><span class="rz-chip">{{ tabLabel(d.type) }}</span></span>
      <span style="width: 90px">
        <span
          class="rz-chip"
          :style="d.status === 'published' ? 'color: var(--rz-success-text)' : ''"
        >{{ d.status === 'published' ? t('Published') : t('Draft') }}</span>
      </span>
      <span class="ct__time">{{ fmt(d.updatedAt) }}</span>
    </NuxtLink>

    <p v-if="rows.length" class="rz-field__hint" style="margin-top: 12px">
      {{ rows.length === 1 ? t('{n} document', { n: rows.length }) : t('{n} documents', { n: rows.length }) }}
      <button type="button" class="ct__refresh" @click="refresh()">{{ t('Refresh') }}</button>
    </p>
  </div>
</template>

<style scoped>
.ct__head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}
.ct__head h1 {
  margin: 0;
  font-size: 32px;
  font-weight: 600;
}
.ct__actions {
  display: flex;
  gap: 8px;
}
.ct__tools {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 18px;
}
.ct__cols {
  display: flex;
  gap: 12px;
  padding: 0 14px 8px;
  font-size: 11.5px;
  font-weight: 600;
  color: var(--rz-text-muted, #5c636a);
  border-bottom: 1px solid var(--rz-border, #dee2e6);
}
.ct__row {
  display: flex;
  gap: 12px;
  align-items: center;
  padding: 12px 14px;
  border-bottom: 1px solid var(--rz-border, #dee2e6);
  color: inherit;
  font-size: 14px;
}
.ct__row:hover {
  background: var(--rz-surface, #f8f9fa);
}
.ct__name {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 2px;
  overflow: hidden;
}
.ct__name strong {
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ct__name em {
  font-style: normal;
  font-family: var(--rz-font-mono, ui-monospace, monospace);
  font-size: 11.5px;
  color: var(--rz-text-muted, #5c636a);
}
.ct__time {
  width: 130px;
  text-align: right;
  font-size: 12px;
  color: var(--rz-text-muted, #5c636a);
  font-family: var(--rz-font-mono, ui-monospace, monospace);
}
.ct__refresh {
  margin-left: 10px;
  background: none;
  border: 0;
  color: var(--rz-primary, #dc3545);
  cursor: pointer;
  font-family: inherit;
  font-size: 12px;
}
</style>
