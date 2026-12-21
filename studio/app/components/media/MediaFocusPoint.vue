<script setup lang="ts">
// The point that stays in view when the picture is cropped (US-R284):
// GTFocusPoint sets it by click or the arrow keys; under it, the picture as a
// wide and a square crop, and a way back to no point.
import { GTButton, GTFocusPoint, focusToObjectPosition, type FocusPointValue } from '@grundtone/vue'

defineProps<{ src: string; alt: string; modelValue: FocusPointValue | null; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [FocusPointValue | null] }>()
const { t } = useT()

const valueText = (p: FocusPointValue | null) =>
  p ? t('{x}% across, {y}% down', { x: Math.round(p.x * 100), y: Math.round(p.y * 100) }) : t('No focus point, the middle stays in view')
</script>

<template>
  <div class="mf">
    <GTFocusPoint
      :model-value="modelValue"
      :src="src"
      :alt="alt"
      :label="t('Focus point')"
      :hint="t('Click the picture to set the focus point. Move it with the arrow keys (Shift for bigger steps), and remove it with Delete.')"
      :disabled="disabled"
      :value-text="valueText"
      @update:model-value="(v: FocusPointValue | null) => emit('update:modelValue', v)"
    />
    <div class="mf__crops" aria-hidden="true">
      <img :src="src" alt="" class="mf__crop mf__crop--wide" :style="{ objectPosition: focusToObjectPosition(modelValue) }" />
      <img :src="src" alt="" class="mf__crop mf__crop--square" :style="{ objectPosition: focusToObjectPosition(modelValue) }" />
    </div>
    <GTButton v-if="modelValue && !disabled" type="button" variant="link" size="sm" @click="emit('update:modelValue', null)">
      {{ t('Reset focus point') }}
    </GTButton>
  </div>
</template>

<style scoped>
.mf :deep(.gt-focus-point__image) {
  max-height: 260px;
  object-fit: contain;
}
.mf__crops {
  display: flex;
  gap: 8px;
  margin-top: 8px;
}
.mf__crop {
  height: 48px;
  object-fit: cover;
  border-radius: 4px;
}
.mf__crop--wide {
  width: 96px;
}
.mf__crop--square {
  width: 48px;
}
</style>
