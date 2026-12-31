<script setup lang="ts">
// History (US-R137): who did what when, newest first, with Restore. Restoring
// makes that version the draft; nothing goes live until Publish. Compare shows
// what changed since a version (US-R168).
import { GTButton, GTSpinner } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import EditorStatusLamp from '~/components/editor/StatusLamp.vue'
import { actionLabel, canRestore, nextBefore } from '~/utils/editor/history'
import type { EditorStatus, HistoryEntry, Member } from '~/utils/editor/types'

const props = defineProps<{
  documentId: string
  version: number
  /** What the newest version is to visitors. */
  status: EditorStatus
  canEdit: boolean
  members: Member[]
  /** Where the history comes from, when not the document's own (a global's). */
  fetch?: (before: number | undefined, limit: number) => Promise<HistoryEntry[]>
  /** Whether its versions can be compared with what is on screen. */
  comparable?: boolean
  /** The version it is compared with now. */
  compared?: number
  /** A time in Activity: the version that was the newest then is marked. */
  shown?: { at: string }
}>()
const emit = defineEmits<{ restore: [version: number]; compare: [version: number] }>()
const { t, ago } = useT()
const { editor } = useResonans()

const LIMIT = 30
const entries = ref<HistoryEntry[]>([])
const more = ref<number | null>(null)
const loading = ref(false)
const failed = ref(false)
const pending = ref<HistoryEntry | null>(null)

async function load(before?: number) {
  loading.value = true
  failed.value = false
  try {
    const page = props.fetch ? await props.fetch(before, LIMIT) : await editor.history(props.documentId, before, LIMIT)
    entries.value = before ? [...entries.value, ...page] : page
    more.value = nextBefore(page, LIMIT)
  } catch {
    failed.value = true
  } finally {
    loading.value = false
  }
}
watch(() => [props.documentId, props.version], () => load(), { immediate: true })

const root = useTemplateRef<HTMLElement>('root')
const marked = ref<number>()
/** Reads back to the time, and scrolls to the version of it. */
watch(() => [props.shown, loading.value], async () => {
  if (!props.shown || loading.value || failed.value) return
  const at = Date.parse(props.shown.at)
  const version = entries.value.find((e) => Date.parse(e.createdAt) <= at)?.version
  if (!version) return more.value ? load(more.value) : undefined
  if (version === marked.value) return
  marked.value = version
  await nextTick()
  const row = root.value?.querySelector<HTMLElement>(`[data-version="${version}"]`)
  row?.scrollIntoView({ block: 'center' })
  row?.focus({ preventScroll: true })
}, { immediate: true })
/** What it is compared with, or else what Activity led to. */
const current = computed(() => props.compared ?? marked.value)

const newest = computed(() => entries.value[0]?.version ?? 0)
const who = (id?: string) => props.members.find((m) => m.id === id)?.name || t('Someone')
</script>

<template>
  <section ref="root" class="hp" :aria-label="t('History')">
    <p v-if="failed" class="hp__empty">{{ t('Could not load the history') }}</p>
    <p v-else-if="!loading && !entries.length" class="hp__empty">{{ t('No history yet') }}</p>
    <ol v-if="entries.length" class="hp__list">
      <li v-for="e in entries" :key="e.version" class="hp__row" :class="{ 'hp__row--on': e.version === current }" :aria-current="e.version === current || undefined" :data-version="e.version" tabindex="-1">
        <div class="hp__entry">
          <p class="hp__what"><strong>{{ actionLabel(t, e.action) }}</strong> · {{ who(e.editor) }}</p>
          <p class="hp__when"><time :datetime="e.createdAt">{{ ago(e.createdAt) }}</time> · {{ t('Version {n}', { n: e.version }) }}</p>
        </div>
        <EditorStatusLamp v-if="e.version === newest" :status="status" />
        <GTButton v-if="comparable && canRestore(e, newest)" variant="link" size="sm" :aria-label="t('Compare with version {n}', { n: e.version })" @click="emit('compare', e.version)">{{ t('Compare') }}</GTButton>
        <GTButton v-if="canEdit && canRestore(e, newest)" variant="outlined" size="sm" @click="pending = e">{{ t('Restore') }}</GTButton>
      </li>
    </ol>
    <GTSpinner v-if="loading" size="sm" :aria-label="t('Loading…')" />
    <GTButton v-else-if="more" variant="link" size="sm" @click="load(more)">{{ t('Show older') }}</GTButton>
    <ConfirmDialog
      action="restore"
      :open="!!pending"
      :title="t('Restore version {n}?', { n: pending?.version ?? 0 })"
      :message="t('It becomes the draft. Nothing goes live until you publish.')"
      :confirm-label="t('Restore')"
      :cancel-label="t('Cancel')"
      @update:open="(v: boolean) => { if (!v) pending = null }"
      @confirm="() => { if (pending) emit('restore', pending.version); pending = null }"
    />
  </section>
</template>

<style scoped>
.hp__list { list-style: none; margin: 0; padding: 0; }
.hp__row { display: flex; justify-content: space-between; align-items: center; gap: 8px; padding: 8px 0; border-bottom: 1px solid var(--rz-border); }
.hp__row--on { padding-inline: 8px; margin-inline: -8px; border-radius: 6px; background: var(--rz-selection-soft); }
.hp__entry { flex: 1; min-width: 0; }
.hp__what, .hp__when { margin: 0; }
.hp__when { font-size: 13px; color: var(--rz-text-muted); }
.hp__empty { color: var(--rz-text-muted); }
</style>
