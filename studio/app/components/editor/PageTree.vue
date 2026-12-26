<script setup lang="ts">
// The page tree (US-R110–R112): every document with its lamp, a search, a type
// filter and the legend. A draft that breaks its component's rules, also one
// that was tightened since, has a flag (US-R209). Singleton types are not here: they live in Global
// settings, and the server leaves them out.
// The rows are GTButton "unstyled" in a plain list. GTTreeView (3.13.0) could draw
// them, with the lamp in its #marker slot, but it is a tree to a screen reader
// and the keyboard, where this is a list of links.
import { GTButton, GTIcon, GTSearchField, GTSelect, GTSpinner } from '@grundtone/vue'
import { legend } from '~/utils/editor/status'
import type { TreeItem } from '~/utils/editor/types'

const props = defineProps<{ currentId?: string; types: string[]; canEdit?: boolean }>()
const emit = defineEmits<{ open: [item: TreeItem] }>()
const { t } = useT()
const { editor } = useResonans()

const q = ref('')
const type = ref('')
const items = ref<TreeItem[]>([])
const loading = ref(false)
const failed = ref(false)

async function load() {
  loading.value = true
  failed.value = false
  try {
    items.value = await editor.tree({ q: q.value.trim(), type: type.value, problems: true })
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
watch([q, type], load)
onMounted(load)
defineExpose({ reload: load })

const newDocument = () => navigateTo('/content/new')

const typeOptions = computed(() => [
  { value: '', label: t('All types') },
  ...props.types.map((v) => ({ value: v, label: v })),
])
</script>

<template>
  <nav class="pt" :aria-label="t('Pages')">
    <GTButton v-if="canEdit" variant="outlined" size="sm" @click="newDocument">
      <GTIcon name="plus" size="sm" /> {{ t('New document') }}
    </GTButton>
    <GTSearchField v-model="q" :label="t('Find a page')" :placeholder="t('Title or slug')" :button-label="t('Search')" :debounce="250" />
    <GTSelect placeholder="" v-model="type" :label="t('Type')" :options="typeOptions" size="sm" />
    <GTSpinner v-if="loading" size="sm" :aria-label="t('Loading…')" />
    <p v-else-if="failed" class="pt__empty">{{ t('Could not load the pages') }}</p>
    <p v-else-if="!items.length" class="pt__empty">{{ q || type ? t('No pages match') : t('No pages yet') }}</p>
    <ul v-else class="pt__list">
      <li v-for="it in items" :key="it.id">
        <GTButton
          variant="unstyled"
          class="pt__row"
          :aria-current="it.id === currentId ? 'page' : undefined"
          @click="emit('open', it)"
        >
          <span class="pt__title">{{ it.title || t('Untitled') }}</span>
          <span v-if="it.problems" class="pt__flag" :title="t('Needs fixing before it can be published')">
            <GTIcon name="alert-triangle" size="sm" />
            <span class="rz-visually-hidden">{{ t('Needs fixing before it can be published') }}</span>
          </span>
          <EditorStatusLamp :status="it.status" :schedule="it.scheduledAt" />
        </GTButton>
      </li>
    </ul>
    <ul class="pt__legend" :aria-label="t('What the lamps mean')">
      <li v-for="l in legend(t)" :key="l.state"><EditorStatusLamp :lamp="l" /></li>
    </ul>
  </nav>
</template>

<style scoped>
.pt { display: flex; flex-direction: column; gap: 12px; }
.pt__list, .pt__legend { list-style: none; margin: 0; padding: 0; }
.pt__row { display: flex; width: 100%; justify-content: space-between; gap: 8px; padding: 8px; border-radius: 8px; min-height: 44px; align-items: center; }
.pt__row[aria-current='page'] { background: var(--rz-bg-subtle); font-weight: 600; }
.pt__flag { flex: none; display: inline-flex; color: var(--rz-danger); }
.pt__title { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-align: left; }
.pt__legend { display: flex; flex-wrap: wrap; gap: 6px; border-top: 1px solid var(--rz-border); padding-top: 8px; }
.pt__empty { color: var(--rz-text-muted); margin: 0; }
</style>
