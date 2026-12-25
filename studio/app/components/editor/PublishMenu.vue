<script setup lang="ts">
// The publish menu (US-R131–R134, R136): Publish, and under the arrow
// Publish later, Cancel schedule, Unpublish and Discard changes. The ones that
// cannot be undone by a click ask first, naming the page.
import { GTButton, GTConfirmDialog, GTDateInput, GTInput, GTModal, GTOverflowMenu, GTAlert } from '@grundtone/vue'
import type { OverflowMenuItem } from '@grundtone/vue'
import { partsOf, scheduleLabel, scheduleProblem, toInstant } from '~/utils/editor/schedule'
import type { EditorDocument } from '~/utils/editor/types'

const props = defineProps<{ doc: EditorDocument; dirty: boolean; busy: string; canPublish: boolean; canEdit: boolean }>()
const emit = defineEmits<{
  publish: []
  schedule: [at: Date, done: (ok: boolean) => void]
  cancelSchedule: []
  unpublish: []
  discard: []
}>()
const { t } = useT()

const confirm = ref<'' | 'unpublish' | 'discard' | 'cancel'>('')
const later = ref(false)
const start = partsOf(new Date(Date.now() + 3600_000))
const date = ref(start.date)
const time = ref(start.time)
const problem = ref('')

const items = computed<OverflowMenuItem[]>(() => {
  const out: OverflowMenuItem[] = []
  if (props.canPublish) out.push({ label: t('Publish later…'), value: 'later' })
  if (props.canPublish && props.doc.schedule) out.push({ label: t('Cancel schedule'), value: 'cancel' })
  if (props.canPublish && props.doc.status !== 'draft') out.push({ label: t('Unpublish'), value: 'unpublish', danger: true })
  if (props.canEdit && (props.doc.status === 'changed' || props.dirty)) out.push({ label: t('Discard changes'), value: 'discard', danger: true })
  return out
})

function pick(item: OverflowMenuItem) {
  if (item.value === 'later') {
    problem.value = ''
    later.value = true
  } else if (item.value) confirm.value = item.value as typeof confirm.value
}

function submitLater() {
  const at = toInstant(date.value, time.value)
  const why = scheduleProblem(at)
  problem.value = why ? t(why) : ''
  if (problem.value || !at) return
  emit('schedule', at, (ok) => { if (ok) later.value = false })
}

function confirmed() {
  const what = confirm.value
  confirm.value = ''
  if (what === 'unpublish') emit('unpublish')
  else if (what === 'discard') emit('discard')
  else if (what === 'cancel') emit('cancelSchedule')
}

const dialog = computed(() => {
  const title = props.doc.title || t('Untitled')
  switch (confirm.value) {
    case 'unpublish':
      return { title: t('Unpublish {title}?', { title }), message: t('Visitors can no longer see it. The draft stays.'), label: t('Unpublish') }
    case 'discard':
      return { title: t('Discard changes to {title}?', { title }), message: t('The page goes back to what is published. The changes stay in History.'), label: t('Discard changes') }
    default:
      return { title: t('Cancel the schedule of {title}?', { title }), message: t('The page will not be published by itself.'), label: t('Cancel schedule') }
  }
})
</script>

<template>
  <div class="pm">
    <p v-if="doc.schedule" class="pm__when">
      {{ doc.schedule.failedAt ? t('Scheduled publish failed: {reason}', { reason: doc.schedule.lastError || '' }) : t('Publishes {when}', { when: scheduleLabel(doc.schedule.publishAt) }) }}
    </p>
    <GTButton
      v-if="canPublish"
      variant="primary"
      :loading="busy === 'publish'"
      :disabled="!!busy"
      @click="emit('publish')"
    >
      {{ t('Publish') }}
    </GTButton>
    <GTOverflowMenu v-if="items.length" :items="items" align="right" :aria-label="t('More publishing actions')" @select="pick" />

    <GTConfirmDialog
      :close-label="t('Close')"
      :open="!!confirm"
      :title="dialog.title"
      :message="dialog.message"
      :confirm-label="dialog.label"
      :cancel-label="t('Cancel')"
      destructive
      @update:open="(v: boolean) => { if (!v) confirm = '' }"
      @confirm="confirmed"
    />

    <GTModal :open="later" :title="t('Publish later')" :close-label="t('Close')" @update:open="(v: boolean) => (later = v)">
      <GTDateInput v-model="date" :label="t('Date')" :day-label="t('Day')" :month-label="t('Month')" :year-label="t('Year')" />
      <GTInput v-model="time" :label="t('Time')" :help-text="t('Your own time zone, for example 09:00')" :char-width="8" />
      <GTAlert v-if="problem" variant="error">{{ problem }}</GTAlert>
      <div class="pm__actions">
        <GTButton variant="secondary" @click="later = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" :loading="busy === 'schedule'" @click="submitLater">{{ t('Schedule') }}</GTButton>
      </div>
    </GTModal>
  </div>
</template>

<style scoped>
.pm { display: flex; align-items: center; gap: 8px; }
.pm__when { margin: 0; color: var(--rz-text-muted); font-size: 13px; }
.pm__actions { display: flex; gap: 8px; justify-content: flex-end; margin-top: 16px; }
</style>
