<script setup lang="ts">
// History (US-R135): who did what when, newest first, with Restore. Restoring
// makes that version the draft; nothing goes live until Publish.
import { GTButton, GTConfirmDialog, GTSpinner } from '@grundtone/vue'
import { actionLabel, canRestore, nextBefore } from '~/utils/editor/history'
import { relativeTime } from '~/utils/editor/comments'
import type { HistoryEntry, Member } from '~/utils/editor/types'

const props = defineProps<{
  documentId: string
  version: number
  canEdit: boolean
  members: Member[]
  /** Where the history comes from, when not the document's own (a global's). */
  fetch?: (before: number | undefined, limit: number) => Promise<HistoryEntry[]>
}>()
const emit = defineEmits<{ restore: [version: number] }>()
const { t } = useT()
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

const newest = computed(() => entries.value[0]?.version ?? 0)
const who = (id?: string) => props.members.find((m) => m.id === id)?.name || t('Someone')
</script>

<template>
  <section class="hp" :aria-label="t('History')">
    <p v-if="failed" class="hp__empty">{{ t('Could not load the history') }}</p>
    <ol class="hp__list">
      <li v-for="e in entries" :key="e.version" class="hp__row">
        <div>
          <p class="hp__what"><strong>{{ t(actionLabel(e.action)) }}</strong> · {{ who(e.editor) }}</p>
          <p class="hp__when"><time :datetime="e.createdAt">{{ t(relativeTime(e.createdAt)) }}</time> · {{ t('Version {n}', { n: e.version }) }}</p>
        </div>
        <GTButton v-if="canEdit && canRestore(e, newest)" variant="outlined" size="sm" @click="pending = e">{{ t('Restore') }}</GTButton>
      </li>
    </ol>
    <GTSpinner v-if="loading" size="sm" :aria-label="t('Loading…')" />
    <GTButton v-else-if="more" variant="link" size="sm" @click="load(more)">{{ t('Show older') }}</GTButton>
    <GTConfirmDialog
      :close-label="t('Close')"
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
.hp__what, .hp__when { margin: 0; }
.hp__when { font-size: 13px; color: var(--rz-text-muted); }
.hp__empty { color: var(--rz-text-muted); }
</style>
