<script setup lang="ts">
// Undo and Redo of what is being edited (US-R122), in the bar of a page and of
// Global settings.
import { GTIconButton } from '@grundtone/vue'

defineProps<{ canUndo: boolean; canRedo: boolean }>()
const emit = defineEmits<{ undo: []; redo: [] }>()
const { t } = useT()
</script>

<template>
  <GTIconButton variant="unstyled" class="rz-quiet" icon="undo" :label="t('Undo')" :disabled="!canUndo" @click="emit('undo')" />
  <GTIconButton variant="unstyled" class="rz-quiet" icon="redo" :label="t('Redo')" :disabled="!canRedo" @click="emit('redo')" />
</template>
