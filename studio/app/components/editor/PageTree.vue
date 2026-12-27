<script setup lang="ts">
// The page tree (US-R110–R112, US-R127): every document with an icon for its
// content type and its lamp, a search, a type and a tag filter and the legend,
// and the Bin at the bottom. A draft that breaks its component's rules, also
// one that was tightened since, has a flag (US-R209). Singleton types are not
// here: they live in Global settings, and the server leaves them out.
// The rows are GTButton "unstyled" in a plain list. GTTreeView could draw them,
// with the lamp in its #marker slot, but it is a tree to a screen reader and
// the keyboard, where this is a list of links.
import { GTAlert, GTButton, GTIcon, GTIconButton, GTSearchField, GTSelect } from '@grundtone/vue'
import PageMenu from '~/components/editor/PageMenu.vue'
import { usePagesChanged } from '~/composables/usePageActions'
import { useProjectTags } from '~/composables/useProjectTags'
import { typeIcon } from '~/utils/editor/contentType'
import { legend } from '~/utils/editor/status'
import type { TreeItem } from '~/utils/editor/types'
import { tabLabel } from '~/utils/names'

const props = defineProps<{ currentId?: string; types: string[]; canEdit?: boolean }>()
const emit = defineEmits<{ open: [item: TreeItem] }>()
const { t } = useT()
const shell = useShell()
const { editor } = useResonans()
const project = useWorkspace().project.value?.id ?? ''

// Another page is another component: what was searched for, and the list with
// its place, wait here for it. They are the project's.
interface Filters { q: string; type: string; tag: string }
interface Seen extends Filters { project: string; items: TreeItem[] | null; /** What `items` answers. */ asked: Filters; scroll: number }
const noFilters = (): Filters => ({ q: '', type: '', tag: '' })
const fresh = (): Seen => ({ project, ...noFilters(), items: null, asked: noFilters(), scroll: 0 })
const seen = useState<Seen>('page-tree', fresh)
if (seen.value.project !== project) seen.value = fresh()

const { tags, labelOf } = useProjectTags()
const failed = ref(false)
let latest = 0

async function load() {
  const mine = ++latest
  const { type, tag } = seen.value
  const q = seen.value.q.trim()
  try {
    const items = await editor.tree({ q, type, tag, problems: true })
    if (mine !== latest) return // a slow answer to an older question
    Object.assign(seen.value, { items, asked: { q, type, tag } })
    failed.value = false
  } catch {
    if (mine === latest) failed.value = true
  }
}
watch(() => [seen.value.q, seen.value.type, seen.value.tag], () => {
  track('editor.tree_filtered', { by: (['q', 'type', 'tag'] as const).filter((k) => seen.value[k]).join(',') })
  void load()
})
watch(usePagesChanged(), load)
onMounted(load)

// A tag that was deleted cannot be chosen away again.
watch(tags, (all) => {
  if (seen.value.tag && !all.some((x) => x.name === seen.value.tag)) seen.value.tag = ''
})
const nothing = computed(() => {
  const { q, type, tag } = seen.value.asked
  if (q || type) return t('No pages match')
  return tag ? t('No pages with this tag') : t('No pages yet')
})
const filtered = computed(() => Object.values(seen.value.asked).some(Boolean))
const clear = () => Object.assign(seen.value, noFilters())

const list = useTemplateRef<HTMLElement>('list')
onMounted(() => { if (list.value) list.value.scrollTop = seen.value.scroll })
const keepPlace = () => { seen.value.scroll = list.value?.scrollTop ?? 0 }

const newDocument = () => shell.openDialog('new-document')
const typeOptions = computed(() => [{ value: '', label: t('All types') }, ...props.types.map((v) => ({ value: v, label: tabLabel(v) }))])
const tagOptions = computed(() => [{ value: '', label: t('All tags') }, ...tags.value.map((x) => ({ value: x.name, label: labelOf(x.name) }))])
</script>

<template>
  <nav class="pt" :aria-label="t('Pages')">
    <div class="pt__head">
      <h2 class="pt__heading">{{ t('Pages') }}</h2>
      <GTIconButton v-if="canEdit" icon="plus" size="sm" :label="t('New document')" @click="newDocument" />
    </div>
    <GTSearchField v-model="seen.q" :label="t('Find a page')" :placeholder="t('Find a page')" size="sm" :button-label="t('Search')" :debounce="250" />
    <GTSelect v-model="seen.type" placeholder="" :aria-label="t('Type')" :options="typeOptions" size="sm" />
    <GTSelect v-if="tags.length" v-model="seen.tag" placeholder="" :aria-label="t('Tag')" :options="tagOptions" size="sm" />

    <div ref="list" class="pt__scroll" @scroll.passive="keepPlace">
      <GTAlert v-if="failed" variant="error" role="alert">
        {{ t('Could not load pages') }}
        <GTButton variant="link" size="sm" @click="load">{{ t('Retry') }}</GTButton>
      </GTAlert>
      <div v-else-if="!seen.items" role="status">
        <span class="rz-visually-hidden">{{ t('Loading…') }}</span>
        <span v-for="n in 6" :key="n" class="pt__skeleton" aria-hidden="true" />
      </div>
      <div v-else-if="!seen.items.length" class="pt__empty" role="status">
        <p>{{ nothing }}</p>
        <GTButton v-if="filtered" variant="outlined" size="sm" @click="clear">{{ t('Clear the filters') }}</GTButton>
        <GTButton v-else-if="canEdit" variant="outlined" size="sm" @click="newDocument">{{ t('New document') }}</GTButton>
      </div>
      <ul v-else class="pt__list">
        <li v-for="it in seen.items" :key="it.id" class="pt__item" :class="{ 'pt__item--current': it.id === currentId }">
          <GTButton variant="unstyled" class="pt__row" :aria-current="it.id === currentId ? 'page' : undefined" @click="emit('open', it)">
            <GTIcon :name="typeIcon(it.type)" size="sm" />
            <span class="pt__title">{{ it.title || t('Untitled') }}</span>
            <span v-if="it.problems" class="pt__flag" :title="t('Needs fixing before it can be published')">
              <GTIcon name="alert-triangle" size="sm" />
              <span class="rz-visually-hidden">{{ t('Needs fixing before it can be published') }}</span>
            </span>
            <EditorStatusLamp :status="it.status" :schedule="it.scheduledAt" dot-only />
            <span class="rz-visually-hidden">{{ tabLabel(it.type) }}</span>
          </GTButton>
          <PageMenu class="pt__menu" :page="it" />
        </li>
      </ul>
    </div>

    <GTButton v-if="canEdit" variant="unstyled" class="pt__row pt__bin" @click="shell.openDialog('bin')">
      <GTIcon name="trash" size="sm" /> {{ t('Bin') }}
    </GTButton>
    <ul class="pt__legend" :aria-label="t('What the lamps mean')">
      <li v-for="l in legend(t)" :key="l.state"><EditorStatusLamp :lamp="l" /></li>
    </ul>
  </nav>
</template>

<style scoped>
.pt { display: flex; flex-direction: column; gap: 8px; height: 100%; min-height: 0; }
.pt__head { display: flex; align-items: center; justify-content: space-between; min-height: 32px; }
/* GTSearchField is at least 27 characters wide, more than the panel. */
.pt :deep(.gt-search-field) { min-width: 0; }
.pt__heading { margin: 0; font-size: 16px; font-weight: 600; }
/* Only the rows scroll: the filters, the Bin and the legend stay. The room at
   the side is for the focus ring. */
.pt__scroll { flex: 1; min-height: 120px; overflow-y: auto; margin: 0 -4px; padding: 4px; }
.pt__list, .pt__legend { list-style: none; margin: 0; padding: 0; }
.pt__item { display: flex; align-items: center; border-radius: 4px; }
.pt__item:hover { background: var(--rz-surface-2); }
.pt__item--current, .pt__item--current:hover { background: var(--rz-selection); color: var(--rz-on-selection); }
.pt__row { flex: 1; min-width: 0; display: flex; align-items: center; justify-content: flex-start; gap: 8px; min-height: 32px; padding: 0 8px; border-radius: 4px; }
.pt__row :deep(.gt-btn__content) { flex: 1; min-width: 0; gap: 8px; }
.pt__title { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-align: left; }
.pt__flag { flex: none; display: inline-flex; color: var(--rz-danger); }
.pt__item--current .pt__flag { color: inherit; }
.pt__menu { flex: none; }
.pt__menu :deep(.gt-overflow-menu__trigger) { min-width: 28px; min-height: 28px; padding: 0; color: inherit; }
/* GTOverflowMenu turns to the right near the window's left edge, where the
   panel would cut it off: here it always opens over the row. */
.pt__menu :deep(.gt-overflow-menu__panel) { right: 0 !important; left: auto !important; }
.pt__bin { flex: none; }
.pt__bin:hover { background: var(--rz-surface-2); }
.pt__legend { flex: none; display: grid; gap: 4px; padding: 8px 0; border-top: 1px solid var(--rz-border); }
.pt__empty { padding: 8px 4px; color: var(--rz-text-muted); }
.pt__empty p { margin: 0 0 8px; }
.pt__skeleton { display: block; height: 16px; margin: 8px 4px 16px; border-radius: 4px; background: var(--rz-surface-2); animation: pt-pulse 1.5s ease-in-out infinite; }
@keyframes pt-pulse { 50% { opacity: 0.5; } }
@media (prefers-reduced-motion: reduce) { .pt__skeleton { animation: none; } }
</style>
