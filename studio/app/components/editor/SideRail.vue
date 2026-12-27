<script setup lang="ts">
// The left side of the editor: Pages or Layers, one at a time. Pressing the
// one that is open closes it, for more room.
import { GTIconButton } from '@grundtone/vue'

const { t } = useT()
// Kept while another page is opened.
const open = useState<'' | 'pages' | 'layers'>('editor-side', () => 'pages')
const panels = computed(() => [
  { id: 'pages', label: t('Pages'), icon: 'file' },
  { id: 'layers', label: t('Layers'), icon: 'layers' },
] as const)
</script>

<template>
  <div class="sr">
    <div class="sr__rail" role="group" :aria-label="t('Side panel')">
      <GTIconButton
        v-for="p in panels"
        :key="p.id"
        variant="unstyled"
        size="lg"
        class="sr__tab"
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
  flex: none;
}
.sr__rail {
  width: 48px;
  flex: none;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
  border-right: 1px solid var(--rz-border);
}
.sr__rail :deep(.sr__tab) {
  width: 36px;
  height: 36px;
  display: grid;
  place-items: center;
  border-radius: var(--rz-radius-sm);
}
.sr__rail :deep(.sr__tab:hover) {
  background: var(--rz-surface-2);
}
.sr__rail :deep(.sr__tab[aria-pressed='true']) {
  background: var(--rz-selection-soft);
}
.sr__panel {
  width: 240px;
  padding: 0 12px;
  border-right: 1px solid var(--rz-border);
  overflow-y: auto;
}
</style>
