<script setup lang="ts">
// The page tree (US-R110–R112, US-R127, US-R167): the folders and every document, with an
// icon for its content type and its lamp, a search, filters with the number of pages they
// leave, the legend, and the Bin at the bottom. The filters are kept in the browser. A draft that breaks its component's rules, also
// one that was tightened since, has a flag (US-R209). Singleton types are not
// here: they live in Global settings, and the server leaves them out.
// The rows (PageBranch) are GTButton "unstyled" in lists in lists. GTTreeView
// has folders too, but only one row at a time has its menu, that menu is outside
// the tree, and an empty folder has no place for the text that says so.
import { GTAlert, GTButton, GTIcon, GTIconButton, GTSearchField, GTSelect, GTSkeleton, GTTag } from '@grundtone/vue'
import PageBranch from '~/components/editor/PageBranch.vue'
import { useFolderActions } from '~/composables/useFolderActions'
import { useNewPageFolder, usePagesChanged } from '~/composables/usePageActions'
import { usePageFolders } from '~/composables/usePageFolders'
import { useProjectTags } from '~/composables/useProjectTags'
import { levelsOf, trailOf } from '~/utils/editor/folders'
import { isPagesShown, type PagesShown } from '~/utils/activity/project'
import { legend } from '~/utils/editor/status'
import { keepFilter, keptFilter, type TreeShow } from '~/utils/editor/treeFilter'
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
interface Filters { q: string; type: string; tags: string[] }
interface Seen extends Filters { project: string; items: TreeItem[] | null; /** What `items` answers. */ asked: Filters & { status?: PagesShown }; scroll: number; /** The folders that are open. */ open: string[]; /** Only some of the pages: those that wait for a review have the oldest first. */ show: TreeShow }
const noFilters = (): Filters => ({ q: '', type: '', tags: [] })
const fresh = (): Seen => ({ project, ...noFilters(), items: null, asked: noFilters(), scroll: 0, open: [], show: ws.role.value === 'reviewer' ? 'waiting' : '', ...keptFilter(project) })
const seen = useState<Seen>('page-tree', fresh)
if (seen.value.project !== project) seen.value = fresh()

// Waiting in Activity has several pages with changes, or planned ones: the
// address says which to show, and is the page's own again.
const route = useRoute()
const router = useRouter()
const side = useState('editor-side', () => 'pages')
watch(() => route.query.pages, (pages) => {
  if (!isPagesShown(pages)) return
  Object.assign(seen.value, noFilters(), { show: pages })
  side.value = 'pages'
  void router.replace({ query: { ...route.query, pages: undefined } })
}, { immediate: true })
/** Which of them the server picks out. */
const status = computed(() => (isPagesShown(seen.value.show) ? seen.value.show : undefined))

const { folders, load: loadFolders } = usePageFolders()
const { question: folderQuestion } = useFolderActions()
const { chosen } = useNewPageFolder()
const { tags, labelOf } = useProjectTags()
const failed = ref(false)
let latest = 0

async function load() {
  const mine = ++latest
  const { type, tags: all } = seen.value
  const q = seen.value.q.trim()
  const only = status.value
  try {
    const [items] = await Promise.all([editor.tree({ q, type, tags: all, status: only, problems: true }), loadFolders()])
    if (mine !== latest) return // a slow answer to an older question
    const { asked } = seen.value
    if (asked.q !== q || asked.type !== type || asked.status !== only || asked.tags.join() !== all.join()) closed.value = []
    Object.assign(seen.value, { items, asked: { q, type, tags: all, status: only } })
    failed.value = false
  } catch {
    if (mine === latest) failed.value = true
  }
}
watch(() => [seen.value.q, seen.value.type, seen.value.tags], () => {
  track('editor.tree_filtered', { by: (['q', 'type', 'tags'] as const).filter((k) => seen.value[k].length).join(',') })
  void load()
})
watch(() => [seen.value.type, seen.value.tags, seen.value.show], () => keepFilter(seen.value, project))
watch(status, load)
watch(usePagesChanged(), load)
onMounted(load)

// A tag that was deleted cannot be chosen away again.
watch(tags, (all) => {
  const left = seen.value.tags.filter((name) => all.some((x) => x.name === name))
  if (left.length < seen.value.tags.length) seen.value.tags = left
})
const nothing = computed(() => {
  if (seen.value.show === 'waiting') return t('No pages are waiting for review')
  const { q, type, tags: all, status: only } = seen.value.asked
  if (q || type || (only && all.length)) return t('No pages match')
  if (only) return only === 'changed' ? t('No pages have unpublished changes') : t('No pages are scheduled')
  if (all.length > 1) return t('No page has all of these tags. Take one away to see more.')
  return all.length ? t('No pages with this tag') : t('No pages yet')
})
const filtered = computed(() => seen.value.show === 'waiting' || Object.values(seen.value.asked).some((x) => x?.length))

// A search opens every folder it finds a page in; what is closed then is closed
// until the next one. Else a folder is closed until someone opens it, or a page
// in it.
const closed = ref<string[]>([])
const inReview = computed(() => (seen.value.items ?? []).filter((it) => it.review === 'in_review').sort((a, b) => (a.sentAt ?? '').localeCompare(b.sentAt ?? '')))
// In turn, so not in their folders.
const level = computed(() => seen.value.show === 'waiting' ? { folders: [], pages: inReview.value } : levelsOf(folders.value, seen.value.items ?? [], { holding: filtered.value, language: locale.value }))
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

/** How many pages the filters leave. */
const count = computed(() => {
  const n = (seen.value.show === 'waiting' ? inReview.value : (seen.value.items ?? [])).length
  return n === 1 ? t('{n} page', { n }) : t('{n} pages', { n })
})
const clear = () => Object.assign(seen.value, noFilters(), { show: '' })
const review = computed({
  get: () => seen.value.show,
  set: (v: TreeShow) => {
    seen.value.show = v
    if (v) track('editor.tree_filtered', { by: v === 'waiting' ? 'review' : v })
  },
})
const reviewOptions = computed(() => [{ value: '', label: t('All pages') }, { value: 'waiting', label: t('Waiting for review ({n})', { n: inReview.value.length }) }, { value: 'changed', label: t('Unpublished changes') }, { value: 'scheduled', label: t('Scheduled') }])

const list = useTemplateRef<HTMLElement>('list')
onMounted(() => { if (list.value) list.value.scrollTop = seen.value.scroll })
const keepPlace = () => { seen.value.scroll = list.value?.scrollTop ?? 0 }

const newDocument = () => shell.openDialog('new-document')
const typeOptions = computed(() => [{ value: '', label: t('All types') }, ...props.types.map((v) => ({ value: v, label: tabLabel(v) }))])
const freeTags = computed(() => tags.value.filter((x) => !seen.value.tags.includes(x.name)).map((x) => ({ value: x.name, label: labelOf(x.name) })))
const addTag = (name: string) => name && (seen.value.tags = [...seen.value.tags, name])
const takeTag = (name: string) => (seen.value.tags = seen.value.tags.filter((x) => x !== name))
</script>

<template>
  <nav class="pt" :aria-label="t('Pages')">
    <div class="pt__head">
      <h2 class="rz-panel-title">{{ t('Pages') }}</h2>
      <div v-if="canEdit">
        <GTIconButton icon="folder-plus" size="sm" :label="t('New folder')" @click="folderQuestion = { ask: 'new', folder: null }" />
        <GTIconButton icon="plus" size="sm" :label="t('New document')" @click="newDocument" />
      </div>
    </div>
    <GTSearchField v-model="seen.q" :label="t('Find a page')" :placeholder="t('Find a page')" size="sm" :button-label="t('Search')" :debounce="250" />
    <GTSelect v-model="seen.type" placeholder="" :aria-label="t('Type')" :options="typeOptions" size="sm" />
    <div v-if="tags.length" class="pt__tags" role="group" :aria-label="t('With all of these tags')">
      <template v-if="seen.tags.length">
        <span class="pt__label" aria-hidden="true">{{ t('With all of these tags') }}</span>
        <ul>
          <li v-for="name in seen.tags" :key="name">
            <GTTag :label="labelOf(name)" size="sm" dismissible :remove-label="(label: string) => t('Remove the tag {name}', { name: label })" @dismiss="takeTag(name)" />
          </li>
        </ul>
      </template>
      <GTSelect v-if="freeTags.length" model-value="" :aria-label="t('Add a tag')" :placeholder="seen.tags.length ? t('Add a tag') : t('All tags')" :options="freeTags" size="sm" @update:model-value="addTag" />
    </div>
    <GTSelect v-model="review" placeholder="" :aria-label="t('Review')" :options="reviewOptions" size="sm" />
    <div class="pt__count" :class="{ 'pt__count--none': !filtered }">
      <b role="status">{{ filtered && seen.items ? count : '' }}</b>
      <GTButton v-if="filtered" variant="link" size="sm" @click="clear">{{ t('Clear the filters') }}</GTButton>
    </div>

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
        <GTButton v-if="!filtered && canEdit" variant="outlined" size="sm" @click="newDocument">{{ t('New document') }}</GTButton>
      </div>
      <PageBranch v-else :level="level" :current-id="currentId" :can-edit="canEdit" :is-open="isOpen" :chosen="chosen" @open="(it: TreeItem) => emit('open', it)" @toggle="toggle" />
      <p v-if="seen.show === 'waiting' && inReview.length" class="pt__hint">{{ ws.role.value === 'reviewer' ? t('The oldest is first. A Reviewer starts with this filter on.') : t('The oldest is first.') }}</p>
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
/* Only the rows scroll: the filters, the Bin and the legend stay. The room at
   the side is for the focus ring. Positioned, so that what is hidden for the eye
   in a row (position: absolute) is cut off here too, and the page behind does
   not get as long as the list. */
.pt__scroll { position: relative; flex: 1; min-height: 120px; overflow-y: auto; margin: 0 -4px; padding: 4px; }
.pt__legend, .pt__tags ul { list-style: none; margin: 0; padding: 0; }
.pt__tags { display: grid; gap: 6px; }
.pt__tags ul { display: flex; flex-wrap: wrap; gap: 4px; }
.pt__label { font-size: 13px; font-weight: 600; }
.pt__count { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 13px; }
.pt__count--none { display: none; }
.pt__row { flex: 1; min-width: 0; display: flex; align-items: center; justify-content: flex-start; gap: 8px; min-height: 32px; padding: 0 8px; border-radius: 4px; }
.pt__row :deep(.gt-btn__content) { flex: 1; min-width: 0; gap: 8px; }
.pt__bin { flex: none; }
.pt__bin:hover { background: var(--rz-surface-2); }
.pt__legend { flex: none; display: grid; gap: 4px; padding-top: 8px; }
.pt__empty { padding: 8px 4px; color: var(--rz-text-muted); }
.pt__hint { margin: 8px 4px; font-size: 13px; color: var(--rz-text-muted); }
.pt__empty p { margin: 0 0 8px; }
/* As far apart as the rows that take their place. */
.pt__waiting { margin: 8px 4px 16px; width: auto; }
</style>
