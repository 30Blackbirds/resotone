<script setup lang="ts">
// The publish menu (US-R131–R135, US-R139, US-R140): Publish, and under the
// arrow Publish later, Cancel schedule, Unpublish and Discard changes. The ones
// that cannot be undone by a click ask first, naming the page.
import { GTButton, GTDateInput, GTIcon, GTInput, GTModal, GTOverflowMenu, GTAlert } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import type { OverflowMenuGroup, OverflowMenuItem } from '@grundtone/vue'
import ZoneNote from '~/components/editor/ZoneNote.vue'
import { useTimeZone } from '~/composables/useTimeZone'
import { partsOf, scheduleProblem, toInstant } from '~/utils/editor/schedule'
import { apiText } from '~/utils/errorText'
import type { EditorDocument } from '~/utils/editor/types'
import { cityOf, ownZone } from '~/utils/zonedTime'

const props = defineProps<{ doc: EditorDocument; /** What the page is called on screen. */ title: string; dirty: boolean; busy: string; canPublish: boolean; canEdit: boolean }>()
const emit = defineEmits<{
  publish: []
  schedule: [at: Date, done: (ok: boolean) => void]
  cancelSchedule: []
  unpublish: []
  discard: []
  review: []
}>()
const { t, dateTime } = useT()

const confirm = ref<'' | 'unpublish' | 'discard' | 'cancel'>('')
const later = ref(false)
const { zone } = useTimeZone()
const date = ref({ day: '', month: '', year: '' })
const time = ref('')
/** When the page is published, with whose clock that is when it is not the
 *  reader's own. */
const publishes = computed(() => {
  const when = dateTime(props.doc.schedule?.publishAt, zone.value)
  return zone.value === ownZone() ? t('Publishes {when}', { when }) : t('Publishes {when}, {city} time', { when, city: cityOf(zone.value) })
})
const problem = ref('')

/** Whether anything here is not what visitors see. */
const differs = computed(() => props.dirty || props.doc.status !== 'published')
/** Why there is no published version to go back to; empty when there is. */
const nothingToDiscard = computed(() => {
  if (props.doc.status === 'draft') return props.doc.publishedAt ? t('Not published') : t('Never published')
  return differs.value ? '' : t('No changes')
})
const groups = computed<OverflowMenuGroup[]>(() => {
  const out: OverflowMenuItem[] = []
  if (props.canPublish) {
    out.push({ label: t('Publish later…'), value: 'later', icon: 'calendar', disabled: props.doc.approvalMissing })
    if (props.doc.schedule) out.push({ label: t('Cancel schedule'), value: 'cancel', icon: 'close' })
    // Where the header has no button for it: a Publisher need not ask.
    if (!props.doc.approvalMissing && differs.value) out.push({ label: t('Send for review…'), value: 'review', icon: 'send' })
    if (props.doc.status !== 'draft') out.push({ label: t('Unpublish'), value: 'unpublish', icon: 'external-link' })
  }
  const why = nothingToDiscard.value
  const discard = { label: t('Discard changes'), value: 'discard', icon: 'undo', disabled: !!why, hint: why }
  return [out, props.canEdit ? [discard] : []].filter((g) => g.length).map((g) => ({ items: g }))
})

function pick(item: OverflowMenuItem) {
  if (item.value === 'later') {
    problem.value = ''
    const start = partsOf(new Date(Date.now() + 3600_000), zone.value)
    date.value = start.date
    time.value = start.time
    later.value = true
  } else if (item.value === 'review') emit('review')
  else if (item.value) confirm.value = item.value as typeof confirm.value
}

function submitLater() {
  const at = toInstant(date.value, time.value, zone.value)
  problem.value = scheduleProblem(t, at)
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

/** Only a saved change is in History. */
const discarded = computed(() => {
  if (!props.dirty) return t('The page goes back to what is published. The changes stay in History.')
  return props.doc.status === 'changed'
    ? t('The page goes back to what is published. The changes you saved stay in History, the others do not.')
    : t('The page goes back to what is published. The changes are not saved, so they are not in History.')
})
const dialog = computed(() => {
  const { title } = props
  switch (confirm.value) {
    case 'unpublish':
      return { action: 'unpublish' as const, title: t('Unpublish {title}?', { title }), message: t('Visitors can no longer see it. The draft stays.'), label: t('Unpublish') }
    case 'discard':
      return { action: 'discard' as const, title: t('Discard changes to {title}?', { title }), message: discarded.value, label: t('Discard changes') }
    default:
      return { action: 'cancel_schedule' as const, title: t('Cancel the schedule of {title}?', { title }), message: t('The page will not be published by itself.'), label: t('Cancel schedule') }
  }
})
</script>

<template>
  <div class="pm">
    <p v-if="doc.schedule" class="pm__when">
      {{ doc.schedule.failedAt ? t('Scheduled publish failed: {reason}', { reason: apiText(t, doc.schedule.lastError || '') ?? t('Something went wrong. Try again.') }) : publishes }}
    </p>
    <div class="pm__split" :class="{ 'pm__split--joined': canPublish }">
      <GTButton
        v-if="canPublish"
        variant="primary"
        size="sm"
        :loading="busy === 'publish'"
        :disabled="!!busy || doc.approvalMissing"
        @click="emit('publish')"
      >
        {{ t('Publish') }}
      </GTButton>
      <GTOverflowMenu v-if="groups.length" :groups="groups" align="right" :aria-label="t('More publishing actions')" @select="pick">
        <template v-if="canPublish" #trigger>
          <GTIcon name="chevron-down" size="sm" aria-hidden="true" />
          <span class="rz-visually-hidden">{{ t('More publishing actions') }}</span>
        </template>
      </GTOverflowMenu>
    </div>

    <ConfirmDialog
      :action="dialog.action"
      :open="!!confirm"
      :title="dialog.title"
      :message="dialog.message"
      :confirm-label="dialog.label"
      :cancel-label="t('Cancel')"
      destructive
      @update:open="(v: boolean) => { if (!v) confirm = '' }"
      @confirm="confirmed"
    />

    <!-- The cursor starts in Day: it is there before anyone can type, and so
         nothing that is typed goes to another control. -->
    <GTModal :open="later" :title="t('Publish later')" initial-focus="input" @update:open="(v: boolean) => (later = v)">
      <p class="pm__what">{{ t('{title} goes live at the chosen time', { title }) }}</p>
      <GTDateInput v-model="date" :label="t('Date')" :day-label="t('Day')" :month-label="t('Month')" :year-label="t('Year')" />
      <GTInput v-model="time" class="pm__time" :label="t('Time')" :char-width="8" />
      <ZoneNote>{{ t('. For example 09:00') }}</ZoneNote>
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
/* One button in two parts, the arrow joined to Publish. */
.pm__split { display: flex; }
.pm__split--joined > :deep(.gt-btn) { height: 28px; min-height: 0; border-radius: 6px 0 0 6px; }
.pm__split--joined :deep(.gt-overflow-menu__trigger) {
  display: grid;
  place-items: center;
  width: auto;
  height: 28px;
  min-height: 0;
  padding: 0 8px;
  border: 1px solid var(--rz-primary);
  border-left-color: color-mix(in srgb, var(--rz-selection) 60%, transparent);
  border-radius: 0 6px 6px 0;
  background: var(--rz-primary);
  color: var(--rz-primary-contrast);
}
.pm__split--joined :deep(.gt-overflow-menu__trigger:hover) { background: var(--rz-primary-dark); }
.pm__when { margin: 0; color: var(--rz-text-muted); font-size: 13px; }
.pm__what { margin: 0 0 16px; color: var(--rz-text-muted); }
.pm__time { margin-top: 12px; }
.pm__actions { display: flex; gap: 8px; justify-content: flex-end; margin-top: 16px; }
</style>
