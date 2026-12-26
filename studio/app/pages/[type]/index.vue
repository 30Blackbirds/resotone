<script setup lang="ts">
// Document list for one doc-type — a generic CMS list (not LMS-specific). v1
// shows title/status/updatedAt metadata; per-type list.columns (schema-driven)
// is a follow-up refinement.
import { lampFor } from '~/utils/editor/status'
import { documentTitle } from '~/utils/fieldLayout'
import { errorText } from '~/utils/errorText'

const { t, dateTime } = useT()
const route = useRoute()
const type = computed(() => route.params.type as string)
const { listDocuments, createDocument, schema } = useResonans()

// A singleton type has one document: this page opens it, or offers to create it
// (no slug to choose), instead of showing a list.
const { data: sch } = await useAsyncData('type-index-schema', () => schema())
const docType = computed(() => sch.value?.docTypes.find((d) => d.type === type.value))
const isSingleton = computed(() => !!docType.value?.singleton)

const { data: docs, refresh, error } = await useAsyncData(
  () => `docs-${type.value}`,
  () => listDocuments(type.value),
  { watch: [type] },
)

watchEffect(() => {
  const only = docs.value?.[0]
  if (isSingleton.value && only) navigateTo(`/${type.value}/${only.id}`, { replace: true })
})

async function createSingleton() {
  try {
    const d = await createDocument({ type: type.value, slug: docType.value?.slug ?? '', title: type.value })
    await navigateTo(`/${type.value}/${d.id}`)
  } catch (e) {
    globalThis.alert(t('Could not create: {message}', { message: errorText(t, e) }))
  }
}

async function create() {
  const slug = globalThis.prompt(t('New {type}: slug?', { type: type.value }))
  if (!slug) return
  const title = globalThis.prompt(t('Title?')) || slug
  try {
    const d = await createDocument({ type: type.value, slug, title })
    await navigateTo(`/${type.value}/${d.id}`)
  } catch (e) {
    globalThis.alert(t('Could not create: {message}', { message: errorText(t, e) }))
  }
}
</script>

<template>
  <div>
    <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 16px">
      <h1 style="text-transform: capitalize; margin: 0">{{ type }}</h1>
      <button v-if="!isSingleton" class="rz-btn rz-btn--primary" @click="create">{{ t('New {type}', { type }) }}</button>
    </div>

    <p v-if="error" class="rz-field__hint" style="color: var(--rz-danger)">{{ errorText(t, error) }}</p>

    <div v-if="isSingleton">
      <p class="rz-field__hint">{{ t('This type has a single document.') }}</p>
      <button v-if="!docs?.length" class="rz-btn rz-btn--primary" @click="createSingleton">{{ t('Create it') }}</button>
    </div>
    <table v-else-if="docs?.length" style="width: 100%; border-collapse: collapse">
      <thead>
        <tr style="text-align: left; border-bottom: 1px solid var(--rz-border)">
          <th style="padding: 8px">{{ t('Title') }}</th>
          <th style="padding: 8px">{{ t('Slug') }}</th>
          <th style="padding: 8px">{{ t('Status') }}</th>
          <th style="padding: 8px">{{ t('Updated') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="d in docs" :key="d.id" style="border-bottom: 1px solid var(--rz-border)">
          <td style="padding: 8px">
            <NuxtLink :to="`/${type}/${d.id}`" style="color: var(--rz-primary)">{{ documentTitle(d, docType?.fields) }}</NuxtLink>
          </td>
          <td style="padding: 8px; color: var(--rz-text-muted)">{{ d.slug }}</td>
          <td style="padding: 8px"><span class="rz-chip">{{ lampFor(t, d.status).label }}</span></td>
          <td style="padding: 8px; color: var(--rz-text-muted)">{{ dateTime(d.updatedAt) }}</td>
        </tr>
      </tbody>
    </table>
    <p v-else class="rz-field__hint">{{ t('No {type} documents yet.', { type }) }}</p>
  </div>
</template>
