<script setup lang="ts">
// Activity > Waiting (US-R344): what waits for the signed-in person: comments,
// pages to review and pages that were sent back. Nothing is shown when nothing
// waits. Each opens the one that has waited longest.
import { GTAlert, GTButton } from '@grundtone/vue'
import type { RouteLocationRaw } from 'vue-router'
import { commentAddress } from '~/utils/editor/comments'
import type { Waiting } from '~/utils/editor/types'

const { t } = useT()
const { editor } = useResonans()
const waiting = ref<Waiting | null>(null)
const failed = ref(false)
onMounted(async () => {
  try {
    waiting.value = await editor.waiting()
  } catch {
    failed.value = true
  }
})

interface Row { kind: 'comment' | 'review' | 'sent_back'; text: string; action: string; to: RouteLocationRaw }
const rows = computed<Row[]>(() => {
  const { comments, reviews, sentBack } = waiting.value ?? {}
  const page = (p: { document: { id: string; type: string } }) => `/${p.document.type}/${p.document.id}`
  const out: Row[] = []
  if (reviews?.first) out.push({ kind: 'review', text: reviews.count === 1 ? t('1 page to review') : t('{n} pages to review', { n: reviews.count }), action: t('Open the oldest'), to: page(reviews.first) })
  if (sentBack?.first) out.push({ kind: 'sent_back', text: sentBack.count === 1 ? t('1 page was sent back to you') : t('{n} pages were sent back to you', { n: sentBack.count }), action: t('Open the page'), to: page(sentBack.first) })
  if (comments?.first) out.push({ kind: 'comment', text: comments.count === 1 ? t('1 comment for you') : t('{n} comments for you', { n: comments.count }), action: t('Reply'), to: commentAddress(comments.first) })
  return out
})
function open(r: Row) {
  track('activity.waiting.action', { kind: r.kind })
  void navigateTo(r.to)
}
</script>

<template>
  <section v-if="failed || rows.length" class="aw" aria-labelledby="activity-waiting">
    <h2 id="activity-waiting" class="aw__heading">{{ t('Waiting') }}</h2>
    <GTAlert v-if="failed" variant="error" role="alert">{{ t('Could not load what is waiting') }}</GTAlert>
    <ul v-else class="aw__list">
      <li v-for="r in rows" :key="r.kind" class="aw__row">
        <span>{{ r.text }}</span>
        <GTButton variant="outlined" size="sm" @click="open(r)">{{ r.action }}</GTButton>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.aw__heading { margin: 0 0 8px; font-size: 17px; font-weight: 600; }
.aw__list { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
.aw__row { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 12px; border: 1px solid var(--rz-border); border-radius: 8px; background: var(--rz-raised); }
</style>
