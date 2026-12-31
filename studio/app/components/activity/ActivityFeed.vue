<script setup lang="ts">
// Who changed what, newest first and by day (US-R340, US-R342, US-R346). It is
// told where the rows come from, what they can be filtered by and where each
// leads, and knows nothing of a project or an organisation. A row leads
// nowhere, and is text, when `placeOf` has no place for it; a place without an
// address is a function that goes there.
import { downloadBlob } from '@grundtone/utils'
import { GTAlert, GTAvatar, GTButton, GTIcon, GTSelect, GTSkeleton, useToast } from '@grundtone/vue'
import type { RouteLocationRaw } from 'vue-router'
import ActivitySentence from '~/components/activity/ActivitySentence.vue'
import EditorStatusLamp from '~/components/editor/StatusLamp.vue'
import { daysOf, timeOf, type ActivityEntry, type ActivityPage, type ActivityQuery } from '~/utils/activity/entries'
import { initials } from '~/utils/editor/comments'
import { rowSchedule } from '~/utils/editor/status'
import type { Member } from '~/utils/editor/types'
import { errorText } from '~/utils/errorText'

const props = defineProps<{
  load: (query: ActivityQuery) => Promise<ActivityPage>
  kinds: { value: string; label: string }[]
  /** Nobody leaves the menu of members out. */
  members: Member[]
  /** The time zone the days and the times are in. */
  zone: string
  placeOf: (e: ActivityEntry) => RouteLocationRaw | (() => void) | undefined
  /** What else to know, after how long the rows are kept. */
  note: string
  /** Gets every row the filters keep as a file; without it there is no Export. */
  exportFile?: (query: ActivityQuery) => Promise<Blob>
  /** The level of the days' headings: one under the heading over the feed. */
  headingLevel?: 2 | 3
}>()
/** What is chosen, for whoever shows the feed in more than one place. */
const filter = defineModel<{ member: string; kind: string }>('filter', { default: () => ({ member: '', kind: '' }) })

const { t, locale } = useT()
const page = ref<ActivityPage | null>(null)
const busy = ref<'' | 'first' | 'older'>('')
const failed = ref<'' | 'first' | 'older'>('')
const announced = ref('')
const end = useTemplateRef<HTMLElement>('end')

const chosen = (): ActivityQuery => ({ member: (props.members.length && filter.value.member) || undefined, kind: filter.value.kind || undefined })

let latest = 0
async function read(cursor?: string) {
  const mine = ++latest
  const what = cursor ? 'older' : 'first'
  busy.value = what
  failed.value = announced.value = ''
  try {
    const found = await props.load({ ...chosen(), cursor })
    if (mine !== latest) return // a slow answer to an older question
    page.value = cursor && page.value ? { ...found, entries: [...page.value.entries, ...found.entries] } : found
    if (!cursor) return
    announced.value = t('{n} older rows', { n: found.entries.length })
    // The button that had the focus is gone.
    await nextTick()
    if (!found.nextCursor) end.value?.focus()
  } catch {
    if (mine === latest) failed.value = what
  } finally {
    if (mine === latest) busy.value = ''
  }
}
onMounted(() => read())
// Not in choose(): the owner of the filter hands the new one back first.
watch(filter, () => read())

function choose(by: 'member' | 'kind', value: string) {
  filter.value = { ...filter.value, [by]: value }
  track('activity.filtered', { by })
}

const toast = useToast()
const exporting = ref(false)
async function runExport() {
  exporting.value = true
  try {
    downloadBlob(await props.exportFile!(chosen()), 'activity.csv')
  } catch (e) {
    toast.error(`${t('Export failed')}. ${errorText(t, e)}`)
  } finally {
    exporting.value = false
  }
}

const memberOptions = computed(() => [{ value: '', label: t('All members') }, ...props.members.map((m) => ({ value: m.id, label: m.name }))])
const kindOptions = computed(() => [{ value: '', label: t('All kinds') }, ...props.kinds])
const days = computed(() =>
  daysOf(t, locale.value, page.value?.entries ?? [], props.zone).map((d) => ({
    ...d,
    rows: d.entries.map((e) => {
      const place = props.placeOf(e)
      const time = timeOf(locale.value, e.at, props.zone)
      return typeof place === 'function' ? { e, time, go: place } : { e, time, to: place }
    }),
  })),
)
const kept = computed(() => {
  const n = page.value?.daysKept
  return n ? t('Kept for {n} days on this installation', { n }) : t('This installation keeps every row')
})
const opened = (e: ActivityEntry) => track('activity.row_opened', { type: e.target.type })
</script>

<template>
  <div class="af">
    <div class="af__filters">
      <GTSelect v-if="members.length" :model-value="filter.member" size="sm" placeholder="" :aria-label="t('Member')" :options="memberOptions" @update:model-value="(v: string) => choose('member', v)" />
      <GTSelect :model-value="filter.kind" size="sm" placeholder="" :aria-label="t('Kind')" :options="kindOptions" @update:model-value="(v: string) => choose('kind', v)" />
    </div>
    <p class="rz-visually-hidden" role="status">{{ busy ? t('Loading…') : announced }}</p>
    <GTAlert v-if="failed === 'first'" variant="error" role="alert">
      {{ t('Could not load activity') }}
      <GTButton variant="link" size="sm" @click="read()">{{ t('Try again') }}</GTButton>
    </GTAlert>
    <template v-else>
      <div class="af__box" :aria-busy="busy === 'first'">
        <template v-if="busy === 'first'">
          <div v-for="n in 6" :key="n" class="af__row"><GTSkeleton shape="circle" width="24px" height="24px" /><GTSkeleton shape="block" height="16px" /></div>
        </template>
        <p v-else-if="page && !days.length" class="af__none" role="status">{{ t('Nothing here') }}</p>
        <section v-for="d in busy === 'first' ? [] : days" :key="d.date" :aria-labelledby="`activity-${d.date}`">
          <component :is="`h${headingLevel ?? 3}`" :id="`activity-${d.date}`" class="af__day">{{ d.label }}</component>
          <ul class="af__rows">
            <li v-for="{ e, to, go, time } in d.rows" :key="e.id" class="af__row" :class="{ 'af__row--link': to || go }">
              <span v-if="e.action === 'webhook.failed'" class="af__alert"><GTIcon name="alert-triangle" size="sm" /></span>
              <GTAvatar v-else class="rz-initials" :class="{ 'rz-initials--unknown': !e.actor.person && e.actor.type !== 'system' }" :initials="initials(e.actor.person?.name ?? '')" size="xs" decorative />
              <NuxtLink v-if="to" :to="to" class="af__said" @click="opened(e)"><ActivitySentence :entry="e" /></NuxtLink>
              <button v-else-if="go" type="button" class="af__said" @click="opened(e), go()"><ActivitySentence :entry="e" /></button>
              <span v-else class="af__said"><ActivitySentence :entry="e" /></span>
              <EditorStatusLamp v-if="e.kind === 'pages' && e.target.status" class="af__status" :status="e.target.status" size="md" :schedule="rowSchedule(e.target)" />
              <time class="af__time" :datetime="e.at">{{ time }}</time>
            </li>
          </ul>
        </section>
      </div>
      <div v-if="page" class="af__foot">
        <p>{{ kept }}. {{ note }}</p>
        <div class="af__more">
          <GTButton v-if="page.nextCursor" variant="outlined" size="sm" raised :loading="busy === 'older'" @click="read(page.nextCursor)">{{ t('Load older') }}</GTButton>
          <p v-else-if="days.length" ref="end" tabindex="-1">{{ page.daysKept ? t('That is all we keep') : t('That is everything') }}</p>
          <GTButton v-if="exportFile && days.length" variant="outlined" size="sm" raised :loading="exporting" @click="runExport"><GTIcon name="download" size="sm" /> {{ t('Export') }}</GTButton>
        </div>
      </div>
      <GTAlert v-if="failed === 'older'" variant="error" role="alert">{{ t('Could not load activity') }}</GTAlert>
    </template>
  </div>
</template>

<style scoped>
.af { container-type: inline-size; font-size: 14px; line-height: 21px; }
.af__filters { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px; margin-bottom: 12px; }
.af__filters > * { min-width: 0; }
.af__box { border: 1px solid var(--rz-border-strong); border-radius: 6px; background: var(--rz-surface); overflow: hidden; }
.af__day { margin: 0; padding: 0 16px; background: var(--rz-bg-subtle); border-bottom: 1px solid var(--rz-border); font: 400 12px/32px var(--rz-font); color: var(--rz-text-muted); }
.af__rows { list-style: none; margin: 0; padding: 0; }
.af__row { position: relative; margin: 0; display: grid; grid-template-columns: var(--activity-lead, 40px) minmax(0, 1fr) auto auto; align-items: center; gap: 0 16px; min-height: 40px; padding: 7px 16px; box-sizing: border-box; border-bottom: 1px solid var(--rz-border); }
.af__box > :last-child .af__row:last-child, .af__box > .af__row:last-child { border-bottom: 0; }
.af__row--link:hover { background: var(--rz-bg-subtle); }
.af__said { padding: 0; border: 0; background: none; font: inherit; text-align: start; color: inherit; text-decoration: none; overflow-wrap: anywhere; }
button.af__said { cursor: pointer; }
/* All of the row is the link. */
.af__row--link .af__said::after { content: ''; position: absolute; inset: 0; }
.af__said:focus-visible { outline: 0; }
.af__said:focus-visible::after { outline: 2px solid var(--rz-focus); outline-offset: -2px; }
.af__alert { display: grid; place-items: center; width: 24px; height: 24px; box-sizing: border-box; border: 1px solid var(--rz-danger); border-radius: 50%; color: var(--rz-danger); }
.af__status { min-width: 104px; }
.af__time { grid-column: 4; color: var(--rz-text-muted); font-variant-numeric: tabular-nums; }
.af__none { margin: 0; padding: 24px 16px; color: var(--rz-text-muted); }
.af__foot { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px 16px; margin: 12px 0; font-size: 12px; color: var(--rz-text-muted); }
.af__foot p { margin: 0; }
.af__more { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
/* No room beside the sentence: the status is under it. */
@container (max-width: 560px) {
  .af__row { grid-template-columns: 24px minmax(0, 1fr) auto; align-items: start; column-gap: 12px; padding-inline: 12px; }
  .af__time { grid-area: 1 / 3; }
  .af__status { grid-area: 2 / 2; }
  .af__filters > * { flex: 1; }
}
</style>
