<script setup lang="ts">
// Someone else saved while this person edited (version conflict, US-R130).
// Both choices keep the newest version in History; "Keep mine" puts the
// person's changes on top of it, unsaved, so they can look before saving.
import { GTButton, GTModal } from '@grundtone/vue'
import type { Member } from '~/utils/editor/types'

const props = defineProps<{ conflict: { editor: string; updatedAt: string } | null; members: Member[]; title?: string }>()
const emit = defineEmits<{ resolve: [keep: 'mine' | 'theirs'] }>()
const { t } = useT()
const who = computed(() => props.members.find((m) => m.id === props.conflict?.editor)?.name || t('Someone else'))
</script>

<template>
  <GTModal :open="!!conflict" :title="title || t('This page changed while you edited it')" persistent>
    <p>{{ t('{who} saved a newer version. Choose which to keep.', { who }) }}</p>
    <div class="cd">
      <GTButton variant="secondary" @click="emit('resolve', 'theirs')">{{ t('Reload') }}</GTButton>
      <GTButton variant="primary" @click="emit('resolve', 'mine')">{{ t('Keep mine') }}</GTButton>
    </div>
  </GTModal>
</template>

<style scoped>
.cd { display: flex; gap: 8px; justify-content: flex-end; margin-top: 16px; }
</style>
