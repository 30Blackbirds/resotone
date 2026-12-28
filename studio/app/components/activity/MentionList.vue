<script setup lang="ts">
// Activity > Mentions (US-R128): the comments that mention the signed-in
// person, newest first. Each opens its page with Comments open.
import { GTAlert, GTAvatar } from '@grundtone/vue'
import CommentText from '~/components/editor/CommentText.vue'
import { commentAddress, initials } from '~/utils/editor/comments'
import type { Mention } from '~/utils/editor/types'

const { t, ago } = useT()
const { editor } = useResonans()
const list = ref<Mention[] | null>(null)
const failed = ref(false)
onMounted(async () => {
  try {
    list.value = await editor.mentions()
  } catch {
    failed.value = true
  }
})
</script>

<template>
  <GTAlert v-if="failed" variant="error" role="alert">{{ t('Could not load the mentions') }}</GTAlert>
  <p v-else-if="!list" class="rz-field__hint" role="status">{{ t('Loading…') }}</p>
  <p v-else-if="!list.length" class="rz-field__hint">{{ t('No one has mentioned you yet') }}</p>
  <ul v-else class="am" :aria-label="t('Mentions')">
    <li v-for="m in list" :key="m.id">
      <NuxtLink :to="commentAddress(m)" class="am__row">
        <GTAvatar :initials="initials(m.authorName)" :name="m.authorName || t('Someone')" size="sm" />
        <div>
          <p class="am__meta">
            <strong>{{ m.authorName || t('Someone') }}</strong> · {{ m.document.title || t('Untitled') }} · <time :datetime="m.createdAt">{{ ago(m.createdAt) }}</time>
          </p>
          <CommentText :comment="m" />
        </div>
      </NuxtLink>
    </li>
  </ul>
</template>

<style scoped>
.am { list-style: none; margin: 0; padding: 0; display: grid; gap: 8px; }
.am__row { display: flex; gap: 8px; padding: 12px; border: 1px solid var(--rz-border); border-radius: 8px; background: var(--rz-raised); color: inherit; }
.am__row:hover { border-color: var(--rz-primary); }
.am__meta { margin: 0; font-size: 13px; color: var(--rz-text-muted); }
</style>
