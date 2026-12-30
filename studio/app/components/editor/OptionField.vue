<script setup lang="ts">
// An Option field (US-R230, US-R231): one or several choices, typed on the
// field or taken from one of the project's lists, shown as a drop-down, radio
// buttons or check boxes, or a search when the list is too long for those. The
// value is stored; the name is what is shown.
import ChoicePicker from '~/components/ChoicePicker.vue'
import type { Field } from '~/composables/useResonans'

const props = defineProps<{ field: Field; modelValue: unknown; labelledBy: string }>()
const emit = defineEmits<{ 'update:modelValue': [unknown] }>()

const { t, locale } = useT()
const group = useId()

const several = computed(() => !!props.field.multiple)
const picked = computed<string[]>(() => {
  const v = props.modelValue
  return Array.isArray(v) ? v.map(String) : v === undefined || v === null || v === '' ? [] : [String(v)]
})
const { choices, many, isGone, nameOf, find } = useChoices(() => props.field, locale, () => picked.value)
// A stored value that is no longer a choice stays on screen, so it is not lost
// by opening the page.
const shown = computed(() => [
  ...choices.value,
  ...picked.value.filter((v) => !choices.value.some((c) => c.value === v)).map((v) => ({ value: v, label: isGone(v) ? t('{value} (no longer a choice)', { value: v }) : v })),
])
const wrong = computed(() => picked.value.some(isGone))

function toggle(value: string, on: boolean) {
  const next = shown.value.map((c) => c.value).filter((v) => (v === value ? on : picked.value.includes(v)))
  emit('update:modelValue', next)
}
</script>

<template>
  <ChoicePicker
    v-if="many"
    :picked="picked"
    :several="several"
    :aria-labelledby="labelledBy"
    :name-of="nameOf"
    :is-gone="isGone"
    :find="find"
    :required="field.required"
    @change="(next) => emit('update:modelValue', several ? next : next[0])"
  />
  <div v-else-if="several || field.display === 'radio'" :role="several ? 'group' : 'radiogroup'" :aria-required="(field.required && !several) || undefined" :aria-labelledby="labelledBy">
    <label v-for="c in shown" :key="c.value" class="of__choice">
      <input v-if="several" type="checkbox" :aria-invalid="isGone(c.value) || undefined" :checked="picked.includes(c.value)" @change="toggle(c.value, ($event.target as HTMLInputElement).checked)" />
      <input v-else type="radio" :name="group" :checked="picked[0] === c.value" @change="emit('update:modelValue', c.value)" />
      <span>{{ c.label }}</span>
    </label>
    <p v-if="!shown.length" class="rz-field__hint">{{ t('No choices yet') }}</p>
  </div>
  <select
    v-else
    class="rz-input"
    :class="{ 'of--wrong': wrong }"
    :aria-invalid="wrong || undefined"
    :aria-required="field.required || undefined"
    :aria-labelledby="labelledBy"
    :value="picked[0] ?? ''"
    @change="emit('update:modelValue', ($event.target as HTMLSelectElement).value || undefined)"
  >
    <option value="">—</option>
    <option v-for="c in shown" :key="c.value" :value="c.value">{{ c.label }}</option>
  </select>
</template>

<style scoped>
.of--wrong,
.of--wrong:hover {
  border-color: var(--rz-danger);
}
.of__choice {
  display: flex;
  gap: 8px;
  align-items: center;
}
</style>
