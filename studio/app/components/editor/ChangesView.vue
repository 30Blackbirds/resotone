<script setup lang="ts">
// Changes (US-R168): the page as it is on screen, unsaved changes too, beside
// what visitors see now or an older version. It only reads.
import { debounce } from '@grundtone/utils'
import { GTAlert, GTBadge, GTButton, GTEmptyState, GTSelect, GTSpinner } from '@grundtone/vue'
import ChangedValue from '~/components/editor/ChangedValue.vue'
import { useNames } from '~/composables/useNames'
import { fieldLabel } from '~/utils/components'
import { placesOf, type Model } from '~/utils/editor/componentTree'
import { comparePages, type Change, type Side } from '~/utils/editor/compare'
import { actionLabel, canRestore } from '~/utils/editor/history'
import type { EditorDocument, HistoryEntry } from '~/utils/editor/types'
import { movedWords, rowLabel } from '~/utils/editor/valueWords'
import { languageName } from '~/utils/media'

const props = defineProps<{
  doc: EditorDocument
  /** The page as it is on screen, with its whole address. */
  now: Side
  /** What the page is called. */
  title: string
  model: Model
  main: string
  languages: readonly string[]
  /** The language components are named in. */
  locale: string
}>()
const emit = defineEmits<{ show: [change: Change] }>()
/** The version compared with; none is the published page. */
const version = defineModel<number>('version')
const { t, locale: speaks, dateTime } = useT()
const { editor, getDocument } = useResonans()
const names = useNames()

const live = computed(() => props.doc.status !== 'draft')

// --- compared with ---
/** The API's own page limit. An older one is chosen in History. */
const MOST = 100
const PUBLISHED = 'published'
const versions = ref<HistoryEntry[]>([])
watch(
  () => [props.doc.id, props.doc.version] as const,
  async ([id]) => {
    const page = await editor.history(id, undefined, MOST).catch(() => null)
    if (page && id === props.doc.id) versions.value = page
  },
  { immediate: true },
)
const publishedLabel = computed(() => {
  if (live.value) return t('Published, {when}', { when: dateTime(props.doc.publishedAt) })
  return props.doc.publishedAt ? t('Not published') : t('Not published yet')
})
const versionLabel = (v: HistoryEntry) => t('Version {n}, {action} {when}', { n: v.version, action: actionLabel(t, v.action).toLocaleLowerCase(speaks.value), when: dateTime(v.createdAt) })
const options = computed(() => {
  // The newest is what is saved now, as in History.
  const older = versions.value.filter((v) => canRestore(v, versions.value[0]!.version))
  const chosen = version.value
  const listed = chosen === undefined || older.some((v) => v.version === chosen)
  return [
    { value: PUBLISHED, label: publishedLabel.value },
    ...older.map((v) => ({ value: String(v.version), label: versionLabel(v) })),
    ...(listed ? [] : [{ value: String(chosen), label: t('Version {n}', { n: chosen }) }]),
  ]
})
const chosen = computed({
  get: () => (version.value === undefined ? PUBLISHED : String(version.value)),
  set: (v: string) => (version.value = v === PUBLISHED ? undefined : Number(v)),
})

// --- the other side ---
const before = shallowRef<Side | null>(null)
const failed = ref(false)
let asked = 0
async function load() {
  const mine = ++asked
  failed.value = false
  if (version.value === undefined && !live.value) return void (before.value = null)
  try {
    const side = version.value === undefined ? await getDocument(props.doc.id) : await editor.version(props.doc.id, version.value)
    if (mine === asked) before.value = side
  } catch {
    if (mine === asked) failed.value = true
  }
}
watch(() => [props.doc.id, version.value], () => (before.value = null))
// The published page is another one after Publish; a version never changes.
watch(() => [props.doc.id, version.value ?? props.doc.publishedAt, live.value], load, { immediate: true })

// While somebody types, the comparison follows a moment behind, as the preview
// does, so a long page never holds the typing back.
const now = shallowRef(props.now)
const follow = debounce(() => (now.value = props.now), 250)
watch(() => props.now, () => follow())
onBeforeUnmount(() => follow.cancel())

const found = computed(() => before.value && comparePages(before.value, now.value, { model: props.model, main: props.main, languages: props.languages, locale: props.locale }))
/** What can be chosen on the page: not what is gone, or no longer in the model. */
const selectable = computed(() => new Set(placesOf(now.value.body, props.model).map((p) => p.key)))
const count = computed(() => {
  if (failed.value || !found.value) return ''
  const n = found.value.count
  if (!n) return t('No changes')
  return n === 1 ? t('1 change') : t('{n} changes', { n })
})
const language = (code: string) => languageName(code, speaks.value)
const tagOf = (c: Change) => {
  if (c.whole) return c.whole === 'added' ? t('Added') : t('Removed')
  return c.moved && !c.rows.length ? t('Moved') : t('Changed')
}
const nothing = computed(() => {
  if (version.value !== undefined) return t('The page is as it was in version {n}.', { n: version.value })
  return t('The page is as it was when it was published.')
})
</script>

<template>
  <section class="cw" :aria-label="t('Changes')" tabindex="0">
    <div class="cw__top">
      <span aria-hidden="true">{{ t('Compared with') }}</span>
      <GTSelect v-model="chosen" class="cw__with" :aria-label="t('Compared with')" :placeholder="t('Compared with')" :options="options" size="sm" />
      <span role="status" class="cw__count">{{ count }}</span>
    </div>
    <GTAlert v-if="failed" variant="error">
      {{ version === undefined ? t('The published page could not be loaded.') : t('Version {n} could not be loaded.', { n: version }) }}
      <GTButton variant="link" size="sm" @click="load">{{ t('Try again') }}</GTButton>
    </GTAlert>
    <GTEmptyState
      v-else-if="version === undefined && !live"
      :heading-level="2"
      :title="doc.publishedAt ? t('This page is not published now') : t('This page has never been published')"
      :text="doc.publishedAt ? t('There is no published page to compare with. Open History to compare with an earlier version.') : t('Everything on it is new. Open History to compare with an earlier version.')"
    />
    <GTSpinner v-else-if="!found" size="sm" :aria-label="t('Loading…')" />
    <template v-else>
      <p v-if="before && before.slug === undefined" class="cw__hint">{{ t('The address this version had is not known.') }}</p>
      <GTEmptyState v-if="!found.count" :heading-level="2" :title="t('Nothing has changed')" :text="nothing" />
      <section v-for="c in found.changes" :key="`${c.whole} ${c.key}`" class="cw__card" :aria-label="c.key ? [c.type, c.title].filter(Boolean).join(' · ') : t('Page')">
        <header>
          <h2><span class="cw__kind">{{ c.key ? c.type : t('Page') }}</span> {{ c.key ? c.title : t('Info') }}</h2>
          <GTBadge variant="neutral" outlined size="sm">{{ tagOf(c) }}</GTBadge>
          <GTButton v-if="selectable.has(c.key)" variant="link" size="sm" @click="emit('show', c)">{{ t('Show on the page') }}</GTButton>
        </header>
        <p v-if="c.moved" class="cw__moved">{{ movedWords(t, c.moved, title) }}</p>
        <dl v-if="c.rows.length">
          <div v-for="(r, i) in c.rows" :key="i" class="cw__row">
            <dt>{{ rowLabel(t, r, fieldLabel, language) }}</dt>
            <dd><ChangedValue :row="r" :names="names" /></dd>
          </div>
        </dl>
      </section>
    </template>
  </section>
</template>

<style scoped>
.cw { display: flex; flex-direction: column; gap: 12px; padding: 16px; overflow-y: auto; border: 1px solid var(--rz-border); border-radius: 12px; background: var(--rz-bg-subtle); }
.cw__top { display: flex; align-items: center; flex-wrap: wrap; gap: 12px; }
.cw__with { width: 320px; max-width: 100%; }
.cw__count, .cw__kind, .cw__hint { color: var(--rz-text-muted); }
.cw__hint, .cw__moved { margin: 0; }
.cw__card { padding: 12px 16px; border: 1px solid var(--rz-border); border-radius: 8px; background: var(--rz-bg); }
.cw__card header { display: flex; align-items: center; gap: 12px; }
.cw__card h2 { flex: 1; min-width: 0; margin: 0; font: 600 15px var(--rz-font); letter-spacing: normal; overflow-wrap: anywhere; }
.cw__kind { margin-right: 4px; font-size: 13px; font-weight: 400; }
.cw__moved { margin-top: 8px; }
.cw dl { margin: 12px 0 0; }
.cw__row { display: grid; grid-template-columns: 104px minmax(0, 1fr); gap: 12px; padding: 8px 0; border-top: 1px solid var(--rz-border); }
.cw__row:last-child { padding-bottom: 0; }
.cw dt { font-size: 13px; color: var(--rz-text-muted); overflow-wrap: anywhere; }
.cw dd { margin: 0; min-width: 0; }
@media (max-width: 720px) { .cw__row { grid-template-columns: 1fr; gap: 4px; } }
</style>
