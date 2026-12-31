<script setup lang="ts">
// Activity > Waiting (US-R344): what needs the signed-in person now. One page
// opens itself; several open the first of them, with the page tree showing
// only those. A build is started from here.
import { GTAlert, GTButton, GTIcon, GTSkeleton, useToast } from '@grundtone/vue'
import { useTimeZone } from '~/composables/useTimeZone'
import { useWebhookCalls } from '~/composables/useWebhookCalls'
import { nearTime } from '~/utils/activity/entries'
import type { PagesShown } from '~/utils/activity/project'
import { commentAddress } from '~/utils/editor/comments'
import type { FailedBuild, Mention, Waiting, WaitingPages } from '~/utils/editor/types'
import { errorText } from '~/utils/errorText'

const { t, locale } = useT()
const { editor } = useResonans()
const { zone } = useTimeZone()
const toast = useToast()
const waiting = ref<Waiting | null>(null)
const failed = ref(false)
const heading = useTemplateRef<HTMLElement>('heading')
async function refresh() {
  const from = document.activeElement
  try {
    waiting.value = await editor.waiting()
    failed.value = false
  } catch {
    failed.value = true
  }
  await nextTick()
  // The row that had the focus is dealt with, and gone.
  if (from && !from.isConnected) heading.value?.focus()
}
onMounted(refresh)

const when = (at: string) => nearTime(t, locale.value, at, zone.value)
const titled = (d: Mention['document']) => d.title || t('Untitled')

// A failed call as useWebhookCalls follows it: one that fails again is another.
type Called = FailedBuild & { lastCall: { at: string } }
const builds = computed<Called[]>(() => (waiting.value?.builds ?? []).map((b) => ({ ...b, lastCall: { at: b.at } })))
const { busy, run, retry } = useWebhookCalls<Called>(() => builds.value, refresh, (b) => t('The call to {name} failed', { name: b.name }))

interface Row { key: string; kind: string; icon: string; text: string; about: string; action: string; label?: string; go: () => unknown }
const open = (d: Mention['document']) => navigateTo(`/${d.type}/${d.id}`)
async function openAll(status: PagesShown) {
  try {
    const [first] = await editor.tree({ status })
    if (first) await navigateTo({ path: `/${first.type}/${first.id}`, query: { pages: status } })
    else await refresh()
  } catch (e) {
    toast.error(errorText(t, e))
  }
}

const rows = computed<Row[]>(() => {
  const w = waiting.value
  if (!w) return []
  const out: Row[] = builds.value.map((b) => ({
    key: b.id,
    kind: b.action,
    icon: 'alert-triangle',
    text: t('Build hook failed'),
    about: [b.name, b.status === 0 ? t('no answer') : b.status, when(b.at)].filter((x) => x !== undefined).join(', '),
    ...(b.action === 'retry'
      ? { action: t('Retry'), label: t('Retry: {name}', { name: b.name }), go: () => retry(b, t('Build hook sent again')) }
      : { action: t('Run now'), label: t('Run now: {name}', { name: b.name }), go: () => run(b) }),
  }))
  const { changed, scheduled, comments } = w
  if (changed.count) {
    out.push({
      key: 'changed', kind: 'changed', icon: 'file-text',
      text: changed.count === 1 ? t('1 page has unpublished changes') : t('{n} pages have unpublished changes', { n: changed.count }),
      about: changed.document ? titled(changed.document) : '',
      action: t('Review changes'),
      go: () => (changed.document ? open(changed.document) : openAll('changed')),
    })
  }
  if (scheduled.count) {
    const next = scheduled.next ? when(scheduled.next) : ''
    out.push({
      key: 'scheduled', kind: 'scheduled', icon: 'clock',
      text: scheduled.count === 1 ? t('1 page is scheduled') : t('{n} pages are scheduled', { n: scheduled.count }),
      about: scheduled.document ? `${titled(scheduled.document)}, ${next}` : t('The first: {when}', { when: next }),
      action: t('Open'),
      go: () => (scheduled.document ? open(scheduled.document) : openAll('scheduled')),
    })
  }
  const { first } = comments
  if (first) {
    out.push({
      key: 'comment', kind: 'comment', icon: 'message-square',
      text: comments.count === 1 ? t('1 comment for you') : t('{n} comments for you', { n: comments.count }),
      about: t('{name} on {page}', { name: first.authorName || t('Someone'), page: titled(first.document) }),
      action: t('Reply'),
      go: () => navigateTo(commentAddress(first)),
    })
  }
  const pages = (kind: 'review' | 'sent_back', { first }: WaitingPages, icon: string, text: string, action: string) => {
    if (first) out.push({ key: kind, kind, icon, text, about: titled(first.document), action, go: () => open(first.document) })
  }
  pages('review', w.reviews, 'check', w.reviews.count === 1 ? t('1 page to review') : t('{n} pages to review', { n: w.reviews.count }), t('Open the oldest'))
  pages('sent_back', w.sentBack, 'undo', w.sentBack.count === 1 ? t('1 page was sent back to you') : t('{n} pages were sent back to you', { n: w.sentBack.count }), t('Open the page'))
  return out
})
function act(r: Row) {
  track('activity.waiting.action', { kind: r.kind })
  void r.go()
}
</script>

<template>
  <section aria-labelledby="activity-waiting">
    <h3 id="activity-waiting" ref="heading" tabindex="-1" class="ac-title">{{ t('Waiting') }}</h3>
    <GTAlert v-if="failed" variant="error" role="alert">{{ t('Could not load what is waiting') }}</GTAlert>
    <div v-else-if="!waiting" class="ac-box aw__none" role="status">
      <span class="rz-visually-hidden">{{ t('Loading…') }}</span>
      <GTSkeleton shape="block" height="40px" />
    </div>
    <p v-else-if="!rows.length" class="ac-box aw__none" role="status">{{ t('Nothing waiting') }}</p>
    <ul v-else class="ac-box aw">
      <li v-for="r in rows" :key="r.key" class="aw__row" :class="{ 'aw__row--failed': r.icon === 'alert-triangle' }">
        <GTIcon :name="r.icon" size="sm" class="aw__icon" />
        <div class="aw__what">
          <div class="aw__words">
            <p class="aw__text">{{ r.text }}</p>
            <p v-if="r.about" class="aw__about">{{ r.about }}</p>
          </div>
          <GTButton variant="outlined" size="sm" raised :aria-label="r.label" :loading="busy === r.key" @click="act(r)">{{ r.action }}</GTButton>
        </div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.aw { list-style: none; margin: 0; padding: 0; }
.aw__row { margin: 0; display: flex; align-items: flex-start; gap: 12px; padding: 12px; border-bottom: 1px solid var(--rz-border); }
.aw__row:last-child { border-bottom: 0; }
.aw__icon { flex: none; margin-top: 3px; color: var(--rz-text-muted); }
.aw__row--failed .aw__icon { color: var(--rz-danger); }
/* The button is under the text when there is no room for it beside. */
.aw__what { flex: 1; display: flex; flex-wrap: wrap; align-items: flex-start; gap: 8px 12px; min-width: 0; }
.aw__words { flex: 1 1 120px; min-width: 0; overflow-wrap: anywhere; }
.aw__text, .aw__about, .aw__none { margin: 0; }
.aw__text { font-weight: 500; }
.aw__about { font-size: 12px; color: var(--rz-text-muted); }
.aw__none { padding: 16px; color: var(--rz-text-muted); }
</style>
