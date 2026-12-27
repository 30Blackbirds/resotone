<script setup lang="ts">
// The left side of the editor: Pages or Layers, one at a time. Pressing the
// one that is open closes it, for more room.
import { GTButton, GTIcon } from '@grundtone/vue'

const { t } = useT()
const open = ref<'' | 'pages' | 'layers'>('pages')
const panels = computed(() => [
  { id: 'pages', label: t('Pages'), icon: 'file' },
  { id: 'layers', label: t('Layers'), icon: 'layers' },
] as const)
</script>

<template>
  <div class="sr">
    <div class="sr__rail" role="group" :aria-label="t('Side panel')">
      <GTButton
        v-for="p in panels"
        :key="p.id"
        variant="unstyled"
        class="sr__tab"
        :title="p.label"
        :aria-label="p.label"
        :aria-pressed="open === p.id"
        @click="open = open === p.id ? '' : p.id"
      >
        <GTIcon :name="p.icon" size="md" />
      </GTButton>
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
.sr__tab {
  width: 36px;
  height: 36px;
  display: grid;
  place-items: center;
  border-radius: var(--rz-radius-sm);
}
.sr__tab:hover {
  background: var(--rz-surface-2);
}
.sr__tab[aria-pressed='true'] {
  background: var(--rz-selection-soft);
}
.sr__panel {
  width: 240px;
  padding: 0 12px;
  border-right: 1px solid var(--rz-border);
  overflow-y: auto;
}
</style>
