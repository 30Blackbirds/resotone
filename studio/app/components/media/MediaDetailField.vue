<script setup lang="ts">
// One text of a file's details: saved when the person leaves it (US-R281),
// with "Saved" under it once it is.
import { GTInput, GTTextarea } from '@grundtone/vue'
import { counterTexts } from '~/utils/grundtoneTexts'

defineProps<{
  modelValue: string
  label: string
  helpText?: string
  placeholder?: string
  /** The longest text the server takes. */
  max?: number
  /** Several lines, with a counter. */
  area?: boolean
  readonly?: boolean
  saved?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [string]; leave: [] }>()
const { t } = useT()
</script>

<template>
  <div @focusout="emit('leave')">
    <GTTextarea
      v-if="area"
      :model-value="modelValue"
      :label="label"
      :help-text="helpText"
      :placeholder="placeholder"
      :readonly="readonly"
      :max-chars="max"
      v-bind="counterTexts(t)"
      :rows="3"
      block
      @update:model-value="(v: string) => emit('update:modelValue', v)"
    />
    <GTInput
      v-else
      :model-value="modelValue"
      :label="label"
      :help-text="helpText"
      :placeholder="placeholder"
      :readonly="readonly"
      :maxlength="max"
      block
      @update:model-value="(v: string | number) => emit('update:modelValue', String(v))"
      @keydown.enter.prevent="emit('leave')"
    />
    <p v-if="saved" class="mdf__ok" role="status">{{ t('Saved') }}</p>
  </div>
</template>

<style scoped>
.mdf__ok {
  margin: 4px 0 0;
  font-size: 12px;
  color: var(--rz-success-text);
}
</style>
