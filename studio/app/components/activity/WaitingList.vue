<script setup lang="ts">
// Activity > Waiting (US-R344): what waits for the signed-in person. Only
// comments so far; nothing is shown when nothing waits.
import { GTAlert, GTButton } from '@grundtone/vue'
import { commentAddress } from '~/utils/editor/comments'
import type { Waiting } from '~/utils/editor/types'

const { t } = useT()
const { editor } = useResonans()
const comments = ref<Waiting['comments']>({ count: 0 })
const failed = ref(false)
onMounted(async () => {
  try {
    comments.value = (await editor.waiting()).comments
  } catch {
    failed.value = true
  }
})
/** To the one that has waited longest. */
function reply() {
  track('activity.waiting.action', { kind: 'comment' })
  void navigateTo(commentAddress(comments.value.first!))
}
</script>

<template>
  <section v-if="failed || comments.first" class="aw" aria-labelledby="activity-waiting">
    <h2 id="activity-waiting" class="aw__heading">{{ t('Waiting') }}</h2>
    <GTAlert v-if="failed" variant="error" role="alert">{{ t('Could not load what is waiting') }}</GTAlert>
    <div v-else class="aw__row">
      <span>{{ comments.count === 1 ? t('1 comment for you') : t('{n} comments for you', { n: comments.count }) }}</span>
      <GTButton variant="outlined" size="sm" @click="reply">{{ t('Reply') }}</GTButton>
    </div>
  </section>
</template>

<style scoped>
.aw__heading { margin: 0 0 8px; font-size: 17px; font-weight: 600; }
.aw__row { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 12px; border: 1px solid var(--rz-border); border-radius: 8px; background: var(--rz-raised); }
</style>
