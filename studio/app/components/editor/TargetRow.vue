<script setup lang="ts">
// A chosen target as a field shows it (US-R235): its lamp, title, address and
// type, with Change and a cross that clears it, and under it what is wrong
// with it. A file fills in the row itself.
import { GTButton, GTIconButton } from '@grundtone/vue'
import EditorStatusLamp from '~/components/editor/StatusLamp.vue'
import type { TargetWords } from '~/utils/editor/targets'

defineProps<{ words: TargetWords; name: string; readonly?: boolean; /** In a list, which draws the line around it. */ plain?: boolean }>()
const emit = defineEmits<{ change: []; clear: [] }>()
const { t } = useT()
const saidId = useId()
</script>

<template>
  <div role="group" :aria-label="`${name}: ${words.title}`" :aria-describedby="words.error || words.note ? saidId : undefined">
    <div class="tr" :class="{ 'tr--plain': plain, 'tr--wrong': words.error }">
      <slot>
        <EditorStatusLamp v-if="words.status" :status="words.status" dot-only />
        <div class="tr__text">
          <b>{{ words.title }}</b>
          <span v-if="words.sub" class="tr__sub">{{ words.sub }}</span>
        </div>
      </slot>
      <div v-if="!readonly" class="tr__acts">
        <GTButton type="button" size="sm" variant="link" data-choose :aria-label="t('Change {name}', { name: words.title })" @click="emit('change')">{{ t('Change') }}</GTButton>
        <GTIconButton icon="close" size="sm" :label="t('Remove {name}', { name: words.title })" @click="emit('clear')" />
      </div>
    </div>
    <p v-if="words.error || words.note" :id="saidId" class="tr__said" :class="{ 'tr__said--wrong': words.error }">{{ words.error ?? words.note }}</p>
  </div>
</template>

<style scoped>
.tr {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 8px 8px 8px 12px;
  border: 1px solid var(--rz-border-strong);
  border-radius: var(--rz-radius);
  background: var(--rz-bg);
}
.tr--plain {
  padding: 0;
  border: 0;
  background: none;
}
.tr--wrong:not(.tr--plain) {
  border-color: var(--rz-danger);
}
.tr__text {
  display: flex;
  /* In a narrow column the buttons go under the title, not beside half of it. */
  flex: 1 1 110px;
  flex-direction: column;
  min-width: 0;
  overflow-wrap: anywhere;
}
.tr__text b {
  font-weight: 600;
}
.tr__acts {
  display: flex;
  align-items: center;
  gap: 8px;
}
.tr__sub,
.tr__said {
  font-size: 13px;
  color: var(--rz-text-muted);
}
.tr__said {
  margin: 4px 0 0;
}
.tr__said--wrong {
  color: var(--rz-danger);
}
</style>
