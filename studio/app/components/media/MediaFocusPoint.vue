<script setup lang="ts">
// TODO(grundtone): replace with GTFocusPoint when grundtone ships it (requested
// from the grundtone line). A picture where a click, or the arrow keys, sets the
// point that stays in view when the picture is cropped (US-R284).
import { focusFromClick, focusPosition, type Focus } from '~/utils/media'

const props = defineProps<{ src: string; alt: string; modelValue: Focus | null; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [Focus | null] }>()
const { t } = useT()

const point = computed(() => props.modelValue ?? { x: 0.5, y: 0.5 })

function onClick(e: MouseEvent) {
  if (props.disabled) return
  const box = (e.currentTarget as HTMLElement).getBoundingClientRect()
  emit('update:modelValue', focusFromClick(e.clientX - box.left, e.clientY - box.top, box.width, box.height))
}

const STEP = 0.05
function onKey(e: KeyboardEvent) {
  if (props.disabled) return
  const move: Record<string, [number, number]> = {
    ArrowLeft: [-STEP, 0],
    ArrowRight: [STEP, 0],
    ArrowUp: [0, -STEP],
    ArrowDown: [0, STEP],
  }
  const d = move[e.key]
  if (!d) return
  e.preventDefault()
  const clamp = (v: number) => Math.round(Math.min(1, Math.max(0, v)) * 10000) / 10000
  emit('update:modelValue', { x: clamp(point.value.x + d[0]), y: clamp(point.value.y + d[1]) })
}
</script>

<template>
  <div class="mf">
    <div
      class="mf__frame"
      role="slider"
      :tabindex="disabled ? -1 : 0"
      :aria-label="t('Focus point')"
      :aria-valuetext="t('{x}% across, {y}% down', { x: Math.round(point.x * 100), y: Math.round(point.y * 100) })"
      :aria-disabled="disabled || undefined"
      @click="onClick"
      @keydown="onKey"
    >
      <img :src="src" :alt="alt" draggable="false" />
      <span class="mf__dot" :style="{ left: `${point.x * 100}%`, top: `${point.y * 100}%` }" aria-hidden="true" />
    </div>
    <div class="mf__crops" aria-hidden="true">
      <img :src="src" alt="" class="mf__crop mf__crop--wide" :style="{ objectPosition: focusPosition(modelValue) }" />
      <img :src="src" alt="" class="mf__crop mf__crop--square" :style="{ objectPosition: focusPosition(modelValue) }" />
    </div>
    <button v-if="modelValue && !disabled" type="button" class="mf__reset" @click="emit('update:modelValue', null)">
      {{ t('Reset focus point') }}
    </button>
  </div>
</template>

<style scoped>
.mf__frame {
  position: relative;
  cursor: crosshair;
  border-radius: 8px;
  overflow: hidden;
  background: var(--rz-surface-2, #ece9e2);
}
.mf__frame[aria-disabled='true'] {
  cursor: default;
}
.mf__frame:focus-visible {
  outline: 2px solid var(--rz-primary, #dc3545);
  outline-offset: 2px;
}
.mf__frame img {
  display: block;
  width: 100%;
  max-height: 260px;
  object-fit: contain;
  user-select: none;
}
.mf__dot {
  position: absolute;
  width: 18px;
  height: 18px;
  margin: -9px 0 0 -9px;
  border: 2px solid #fff;
  border-radius: 50%;
  box-shadow: 0 0 0 1px rgb(0 0 0 / 50%);
  pointer-events: none;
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
.mf__reset {
  margin-top: 6px;
  font: inherit;
  font-size: 12px;
  background: none;
  border: 0;
  padding: 0;
  color: var(--rz-text-muted, #5c636a);
  text-decoration: underline;
  cursor: pointer;
}
</style>
