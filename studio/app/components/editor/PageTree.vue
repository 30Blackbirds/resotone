<script setup lang="ts">
// The page tree (US-R110–R112, US-R127, US-R167): the folders and every document, with an
// icon for its content type and its lamp, a search, a type and a tag filter and the legend,
// and the Bin at the bottom. A draft that breaks its component's rules, also
// one that was tightened since, has a flag (US-R209). Singleton types are not
// here: they live in Global settings, and the server leaves them out.
// The rows (PageBranch) are GTButton "unstyled" in lists in lists. GTTreeView
// has folders too, but only one row at a time has its menu, that menu is outside
// the tree, and an empty folder has no place for the text that says so.
import { GTAlert, GTButton, GTIcon, GTIconButton, GTSearchField, GTSelect, GTSkeleton } from '@grundtone/vue'
import PageBranch from '~/components/editor/PageBranch.vue'
import { useFolderActions } from '~/composables/useFolderActions'
import { useNewPageFolder, usePagesChanged } from '~/composables/usePageActions'
import { usePageFolders } from '~/composables/usePageFolders'
import { useProjectTags } from '~/composables/useProjectTags'
import { levelsOf, trailOf } from '~/utils/editor/folders'
import { legend } from '~/utils/editor/status'
import type { PageFolder, TreeItem } from '~/utils/editor/types'
import { tabLabel } from '~/utils/names'

const props = defineProps<{ currentId?: string; types: string[]; canEdit?: boolean }>()
const emit = defineEmits<{ open: [item: TreeItem] }>()
const { t, locale } = useT()
const shell = useShell()
const { editor } = useResonans()
const ws = useWorkspace()
const project = ws.project.value?.id ?? ''

// Another page is another component: what was searched for, and the list with
// its place, wait here for it. They are the project's.
interface Filters { q: string; type: string; tag: string }
interface Seen extends Filters { project: string; items: TreeItem[] | null; /** What `items` answers. */ asked: Filters; scroll: number; /** The folders that are open. */ open: string[]; /** Only what waits for a review, the oldest first. */ waiting: boolean }
const noFilters = (): Filters => ({ q: '', type: '', tag: '' })
const fresh = (): Seen => ({ project, ...noFilters(), items: null, asked: noFilters(), scroll: 0, open: [], waiting: ws.role.value === 'reviewer' })
const seen = useState<Seen>('page-tree', fresh)
if (seen.value.project !== project) seen.value = fresh()

const { folders, load: loadFolders } = usePageFolders()
const { question: folderQuestion } = useFolderActions()
const { chosen } = useNewPageFolder()
const { tags, labelOf } = useProjectTags()
const failed = ref(false)
let latest = 0

async function load() {
  const mine = ++latest
  const { type, tag } = seen.value
  const q = seen.value.q.trim()
  try {
    const [items] = await Promise.all([editor.tree({ q, type, tag, problems: true }), loadFolders()])
    if (mine !== latest) return // a slow answer to an older question
    const { asked } = seen.value
    if (asked.q !== q || asked.type !== type || asked.tag !== tag) closed.value = []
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
  if (seen.value.waiting) return t('No pages are waiting for review')
  const { q, type, tag } = seen.value.asked
  if (q || type) return t('No pages match')
  return tag ? t('No pages with this tag') : t('No pages yet')
})
const filtered = computed(() => seen.value.waiting || Object.values(seen.value.asked).some(Boolean))

// A search opens every folder it finds a page in; what is closed then is closed
// until the next one. Else a folder is closed until someone opens it, or a page
// in it.
const closed = ref<string[]>([])
const inReview = computed(() => (seen.value.items ?? []).filter((it) => it.review === 'in_review').sort((a, b) => (a.sentAt ?? '').localeCompare(b.sentAt ?? '')))
// In turn, so not in their folders.
const level = computed(() => seen.value.waiting ? { folders: [], pages: inReview.value } : levelsOf(folders.value, seen.value.items ?? [], { holding: filtered.value, language: locale.value }))
const isOpen = (f: PageFolder) => (filtered.value ? !closed.value.includes(f.id) : seen.value.open.includes(f.id))
const without = (ids: string[], id: string) => ids.filter((x) => x !== id)
/** Opens the folders down to a place when it is another place than before. The
 *  list is read again after every save, and that must not open a folder that
 *  someone closed since. */
function keepOpenTo(place: () => string | null | undefined) {
  let shown = ''
  watch(() => trailOf(folders.value, place()).map((f) => f.id).join(), (trail) => {
    if (!trail || trail === shown) return
    shown = trail
    seen.value.open = [...new Set([...seen.value.open, ...trail.split(',')])]
  }, { immediate: true })
}
/** Opens or closes a folder. The one opened last is where a new page goes. */
function toggle(f: PageFolder) {
  const opens = !isOpen(f)
  if (filtered.value) closed.value = opens ? without(closed.value, f.id) : [...closed.value, f.id]
  else seen.value.open = opens ? [...seen.value.open, f.id] : without(seen.value.open, f.id)
  if (opens) chosen.value = f.id
  else if (chosen.value === f.id) chosen.value = null
}
// The open page is shown, also when it moved; so is a folder that was made.
keepOpenTo(() => seen.value.items?.find((it) => it.id === props.currentId)?.folderId)
keepOpenTo(() => chosen.value)

const clear = () => Object.assign(seen.value, noFilters(), { waiting: false })
const review = computed({
  get: () => (seen.value.waiting ? 'waiting' : ''),
  set: (v) => {
    seen.value.waiting = v === 'waiting'
    if (v) track('editor.tree_filtered', { by: 'review' })
  },
})
const reviewOptions = computed(() => [{ value: '', label: t('All pages') }, { value: 'waiting', label: t('Waiting for review ({n})', { n: inReview.value.length }) }])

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
      <div v-if="canEdit">
        <GTIconButton icon="folder-plus" size="sm" :label="t('New folder')" @click="folderQuestion = { ask: 'new', folder: null }" />
        <GTIconButton icon="plus" size="sm" :label="t('New document')" @click="newDocument" />
      </div>
    </div>
    <GTSearchField v-model="seen.q" :label="t('Find a page')" :placeholder="t('Find a page')" size="sm" :button-label="t('Search')" :debounce="250" />
    <GTSelect v-model="seen.type" placeholder="" :aria-label="t('Type')" :options="typeOptions" size="sm" />
    <GTSelect v-if="tags.length" v-model="seen.tag" placeholder="" :aria-label="t('Tag')" :options="tagOptions" size="sm" />
    <GTSelect v-model="review" placeholder="" :aria-label="t('Review')" :options="reviewOptions" size="sm" />

    <div ref="list" class="pt__scroll" @scroll.passive="keepPlace">
      <GTAlert v-if="failed" variant="error" role="alert">
        {{ t('Could not load pages') }}
        <GTButton variant="link" size="sm" @click="load">{{ t('Retry') }}</GTButton>
      </GTAlert>
      <div v-else-if="!seen.items" role="status" aria-busy="true">
        <span class="rz-visually-hidden">{{ t('Loading…') }}</span>
        <GTSkeleton v-for="n in 6" :key="n" class="pt__waiting" shape="block" height="16px" />
      </div>
      <div v-else-if="!level.pages.length && !level.folders.length" class="pt__empty" role="status">
        <p>{{ nothing }}</p>
        <GTButton v-if="filtered" variant="outlined" size="sm" @click="clear">{{ t('Clear the filters') }}</GTButton>
        <GTButton v-else-if="canEdit" variant="outlined" size="sm" @click="newDocument">{{ t('New document') }}</GTButton>
      </div>
      <PageBranch v-else :level="level" :current-id="currentId" :can-edit="canEdit" :is-open="isOpen" :chosen="chosen" @open="(it: TreeItem) => emit('open', it)" @toggle="toggle" />
      <p v-if="seen.waiting && inReview.length" class="pt__hint">{{ ws.role.value === 'reviewer' ? t('The oldest is first. A Reviewer starts with this filter on.') : t('The oldest is first.') }}</p>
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
.pt__heading { margin: 0; font-size: 16px; font-weight: 600; }
/* Only the rows scroll: the filters, the Bin and the legend stay. The room at
   the side is for the focus ring. Positioned, so that what is hidden for the eye
   in a row (position: absolute) is cut off here too, and the page behind does
   not get as long as the list. */
.pt__scroll { position: relative; flex: 1; min-height: 120px; overflow-y: auto; margin: 0 -4px; padding: 4px; }
.pt__legend { list-style: none; margin: 0; padding: 0; }
.pt__row { flex: 1; min-width: 0; display: flex; align-items: center; justify-content: flex-start; gap: 8px; min-height: 32px; padding: 0 8px; border-radius: 4px; }
.pt__row :deep(.gt-btn__content) { flex: 1; min-width: 0; gap: 8px; }
.pt__bin { flex: none; }
.pt__bin:hover { background: var(--rz-surface-2); }
.pt__legend { flex: none; display: grid; gap: 4px; padding: 8px 0; border-top: 1px solid var(--rz-border); }
.pt__empty { padding: 8px 4px; color: var(--rz-text-muted); }
.pt__hint { margin: 8px 4px; font-size: 13px; color: var(--rz-text-muted); }
.pt__empty p { margin: 0 0 8px; }
/* As far apart as the rows that take their place. */
.pt__waiting { margin: 8px 4px 16px; width: auto; }
</style>
