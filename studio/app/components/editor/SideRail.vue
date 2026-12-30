<script setup lang="ts">
// The left side of the editor: Pages or Layers, one at a time. Pressing the
// one that is open closes it, for more room.
import { GTIconButton } from '@grundtone/vue'

const { t } = useT()
// Kept while another page is opened.
const open = useState<'' | 'pages' | 'layers'>('editor-side', () => 'pages')
const panels = computed(() => [
  { id: 'pages', label: t('Pages'), icon: 'files' },
  { id: 'layers', label: t('Layers'), icon: 'layers' },
] as const)
</script>

<template>
  <div class="sr">
    <div class="sr__rail rz-rail" role="group" :aria-label="t('Side panel')">
      <GTIconButton
        v-for="p in panels"
        :key="p.id"
        variant="unstyled"
        size="lg"
        :icon="p.icon"
        :label="p.label"
        tooltip-position="right"
        :aria-pressed="open === p.id"
        @click="open = open === p.id ? '' : p.id"
      />
    </div>
    <!-- The page tree stays, with its search, while Layers is shown. -->
    <div v-show="open === 'pages'" class="sr__panel"><slot name="pages" /></div>
    <div v-if="open === 'layers'" class="sr__panel"><slot name="layers" /></div>
  </div>
</template>

<style scoped>
.sr {
  display: flex;
  min-height: 0;
}
.sr__rail {
  border-right: 1px solid var(--rz-ink);
}
.sr__panel {
  width: 256px;
  box-sizing: border-box;
  padding: 16px 12px;
  border-right: 1px solid var(--rz-ink);
  background: var(--rz-surface);
  overflow-y: auto;
}
/* On a phone the panel is under its rail, not beside it. */
@media (max-width: 640px) {
  .sr {
    flex-direction: column;
    border-bottom: 1px solid var(--rz-ink);
  }
  .sr__rail {
    flex-direction: row;
    width: auto;
    padding: 4px 8px;
    border-right: 0;
  }
  .sr__panel {
    width: auto;
    height: 60vh;
    border-right: 0;
  }
}
</style>
