<script setup lang="ts">
// A comment's words as plain text, with those it mentions marked (US-R128). Who
// is mentioned comes from the ids the text holds; someone who is no longer a
// member has no name.
import { textParts } from '~/utils/editor/comments'
import type { Comment } from '~/utils/editor/types'

defineProps<{ comment: Pick<Comment, 'text' | 'mentionNames'> }>()
const { t } = useT()
</script>

<template>
  <p class="ct"><template v-for="(p, i) in textParts(comment.text)" :key="i"><span v-if="'id' in p" class="ct__mention">@{{ comment.mentionNames[p.id] || t('Someone') }}</span><template v-else>{{ p.text }}</template></template></p>
</template>

<style scoped>
.ct { margin: 2px 0 0; white-space: pre-wrap; overflow-wrap: anywhere; }
.ct__mention { padding: 0 4px; border-radius: 4px; font-weight: 500; background: var(--rz-selection-soft); }
</style>
