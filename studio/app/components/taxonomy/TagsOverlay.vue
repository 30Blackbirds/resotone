<script setup lang="ts">
// The Tags overlay (US-R259, US-R264), self-contained so the shell can host
// it. Administrators name the project's tags here; editors put them on
// documents in the editor. Renaming a tag renames it on every document, and
// deleting it takes it off them: the dialog says how many before it asks.
import {
  GTAlert,
  GTButton,
  GTCluster,
  GTConfirmDialog,
  GTEmptyState,
  GTInput,
  GTModal,
  GTOverflowMenu,
  GTSearchField,
  GTSpinner,
  GTStack,
  GTTable,
  GTTag,
  useToast,
} from '@grundtone/vue'
import type { OverflowMenuItem } from '@grundtone/vue'
import { taxonomyRefusal } from '~/composables/useLists'
import { filterTags, useTags, validTagName } from '~/composables/useTags'
import type { Tag } from '~/composables/useTags'
import { MAX_NAME, tagName } from '~/utils/names'

const props = withDefaults(
  // heading: false when the host's frame already titles it (the shell's overlay).
  defineProps<{ canEdit?: boolean; heading?: boolean }>(),
  { canEdit: true, heading: true },
)

const { t } = useT()
const toast = useToast()
const api = useTags()
const refusal = (e: unknown) => taxonomyRefusal(t, e)

const tags = ref<Tag[]>([])
const loading = ref(true)
const loadError = ref('')
const query = ref('')
const shown = computed(() => filterTags(tags.value, query.value))

async function load() {
  loading.value = true
  loadError.value = ''
  try {
    tags.value = await api.tags()
  } catch (e) {
    loadError.value = refusal(e)
  } finally {
    loading.value = false
  }
}

const columns = computed(() => [
  { key: 'label', label: t('Tag') },
  { key: 'name', label: t('Technical name') },
  { key: 'documents', label: t('Documents'), numeric: true },
  { key: 'files', label: t('Files'), numeric: true },
  { key: 'actions', label: t('Actions'), width: 'var(--space-2xl)' },
])

const form = reactive({ open: false, editing: null as Tag | null, label: '', name: '', nameTouched: false, error: '', busy: false })

function startCreate() {
  Object.assign(form, { open: true, editing: null, label: '', name: '', nameTouched: false, error: '' })
}

function startRename(tag: Tag) {
  Object.assign(form, { open: true, editing: tag, label: tag.label, name: tag.name, nameTouched: true, error: '' })
}

watch(
  () => form.label,
  (label) => {
    if (!form.nameTouched) form.name = tagName(label).slice(0, MAX_NAME)
  },
)

const nameError = computed(() =>
  form.name && !validTagName(form.name) ? t('Lower-case letters, digits, - and _.') : '',
)

const renameNote = computed(() =>
  form.editing && form.name !== form.editing.name && form.editing.documents + form.editing.files > 0
    ? t('The new name is put on {n} documents and files.', { n: form.editing.documents + form.editing.files })
    : '',
)

async function save() {
  if (!form.label.trim() || !validTagName(form.name)) {
    form.error = t('Give the tag a label and a technical name.')
    return
  }
  form.busy = true
  form.error = ''
  try {
    if (form.editing) {
      const change: { name?: string; label?: string } = { label: form.label }
      if (form.name !== form.editing.name) change.name = form.name
      await api.rename(form.editing.name, change)
      toast.success(t('Tag saved'))
    } else {
      await api.create(form.name, form.label)
      toast.success(t('Tag created'))
    }
    form.open = false
    await load()
  } catch (e) {
    form.error = refusal(e)
  } finally {
    form.busy = false
  }
}

const confirm = reactive({ open: false, tag: null as Tag | null, busy: false })

async function remove() {
  if (!confirm.tag) return
  confirm.busy = true
  try {
    const n = await api.remove(confirm.tag.name)
    toast.success(t('Tag deleted and taken off {n} documents and files', { n }))
    confirm.open = false
    await load()
  } catch (e) {
    confirm.open = false
    toast.error(refusal(e))
  } finally {
    confirm.busy = false
  }
}

const menu = (): OverflowMenuItem[] => [
  { label: t('Rename'), value: 'rename' },
  { label: t('Delete'), value: 'delete', danger: true },
]

function onMenu(tag: Tag, item: OverflowMenuItem) {
  if (item.value === 'rename') startRename(tag)
  else if (item.value === 'delete') Object.assign(confirm, { open: true, tag, busy: false })
}

const asTag = (row: Record<string, unknown>) => row as unknown as Tag

onMounted(load)
</script>

<template>
  <GTStack as="section" :aria-label="t('Tags')">
    <GTCluster as="header" align="start" justify="between">
      <div>
        <h2 v-if="props.heading" class="to__title">{{ t('Tags') }}</h2>
        <p class="to__lede">{{ t('One set of tags for the whole project. Editors put them on documents; sites filter by them.') }}</p>
      </div>
      <GTButton v-if="props.canEdit" variant="primary" @click="startCreate">{{ t('New tag') }}</GTButton>
    </GTCluster>

    <GTAlert v-if="loadError" variant="error" role="alert">{{ loadError }}</GTAlert>
    <GTCluster v-else-if="loading" as="p" gap="sm" class="to__wait"><GTSpinner size="sm" :aria-label="t('Loading…')" /> {{ t('One moment…') }}</GTCluster>
    <GTEmptyState v-else-if="!tags.length" :heading-level="3" :title="t('No tags yet')" :text="t('Create the tags editors may use.')" />
    <template v-else>
      <GTSearchField v-model="query" :label="t('Search tags')" :placeholder="t('Search tags')" :button-label="t('Search')" />
      <GTEmptyState v-if="!shown.length" live :heading-level="3" :title="t('No tags match')" />
      <GTTable v-else :columns="columns" :rows="shown as unknown as Record<string, unknown>[]" :caption="t('Tags')" density="compact">
        <template #cell-label="{ row }"><GTTag :label="String(row.label)" /></template>
        <template #cell-name="{ value }"><code>{{ value }}</code></template>
        <template #cell-actions="{ row }">
          <GTOverflowMenu
            v-if="props.canEdit"
            :items="menu()"
            align="right"
            :aria-label="t('Actions for {name}', { name: String(row.label) })"
            @select="onMenu(asTag(row), $event)"
          />
        </template>
      </GTTable>
    </template>

    <GTModal v-model:open="form.open" :title="form.editing ? t('Rename tag') : t('New tag')" :close-label="t('Close')">
      <GTStack as="form" @submit.prevent="save">
        <GTAlert v-if="form.error" variant="error" role="alert">{{ form.error }}</GTAlert>
        <GTInput v-model="form.label" :label="t('Label')" name="label" block required />
        <GTInput
          v-model="form.name"
          :label="t('Technical name')"
          name="name"
          block
          required
          :help-text="t('Sites filter by this name.')"
          :error-text="nameError"
          @input="form.nameTouched = true"
        />
        <GTAlert v-if="renameNote" variant="info">{{ renameNote }}</GTAlert>
      </GTStack>
      <template #footer>
        <GTButton variant="outlined" @click="form.open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" :loading="form.busy" @click="save">{{ t('Save') }}</GTButton>
      </template>
    </GTModal>

    <GTConfirmDialog
      :close-label="t('Close')"
      v-model:open="confirm.open"
      :title="t('Delete the tag {label}?', { label: confirm.tag?.label ?? '' })"
      :message="t('It is taken off {n} documents and files. This cannot be undone.', {
        n: (confirm.tag?.documents ?? 0) + (confirm.tag?.files ?? 0),
      })"
      :confirm-label="t('Delete')"
      :cancel-label="t('Cancel')"
      :loading="confirm.busy"
      destructive
      @confirm="remove"
    />
  </GTStack>
</template>

<style scoped>
.to__title {
  margin: 0;
}
.to__lede {
  margin: var(--space-xs) 0 0;
  color: var(--color-text-secondary);
}
.to__wait {
  margin: 0;
  color: var(--color-text-secondary);
}
</style>
