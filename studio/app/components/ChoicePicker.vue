<script setup lang="ts">
// Chooses from a list with more choices than a drop-down can hold (US-R254):
// Grundtone's search field with Studio's words, for one choice or several. The
// search is the server's. What names the field goes to it as `label` or as
// `aria-labelledby`.
import { GTIcon, GTItemPicker, type ItemPickerItem } from '@grundtone/vue'
import type { Choice } from '~/utils/fieldOptions'

/** How many are shown at a time. */
const MOST = 20

defineOptions({ inheritAttrs: false })
const props = defineProps<{
  picked: string[]
  several?: boolean
  nameOf: (value: string) => string
  isGone: (value: string) => boolean
  /** What is said about a choice that is gone, when it is more than that. */
  goneText?: string
  find: (search: string, limit: number) => Promise<{ choices: Choice[]; total: number }>
  label?: string
  helpText?: string
  errorText?: string
  required?: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{ change: [picked: string[]] }>()
const { t } = useT()

const chosen = computed<ItemPickerItem[]>(() =>
  props.picked.map((value) => ({ value, label: props.nameOf(value), errorText: props.isGone(value) ? (props.goneText ?? t('No longer a choice')) : undefined })),
)

const asked = ref('')
/** The answer to what is asked; none while it is awaited. */
const found = shallowRef<Choice[]>()
function ask(text: string) {
  asked.value = text
  found.value = undefined
}
async function search(text: string) {
  const { choices, total } = await props.find(text.trim(), MOST)
  if (text === asked.value) found.value = choices
  return { items: choices.map(({ value, label }) => ({ value, label, description: value === label ? undefined : value })), total }
}
// The field leaves out what is chosen, so a search can find that alone.
const nothing = computed(() => {
  if (!found.value || found.value.some((c) => !props.picked.includes(c.value))) return ''
  return found.value.length ? t('What matches is chosen already') : t('No choice is called “{text}”', { text: asked.value.trim() })
})
/** The field shows that nothing was found, but does not read it out. */
const focused = ref(false)
</script>

<template>
  <div class="cp">
    <GTItemPicker
      v-bind="$attrs"
      compact
      mark-match
      data-own-undo
      :model-value="chosen"
      :multiple="several"
      :find="search"
      :label="label"
      :help-text="helpText"
      :error-text="errorText"
      :required="required"
      :disabled="disabled"
      :search-label="several ? t('Search and add') : t('Search and choose')"
      :no-results-text="nothing"
      :failed-text="t('The search failed.')"
      :retry-text="t('Try again')"
      :loading-text="t('One moment…')"
      :more-text="(n, total) => t('The first {n} of {total}. Write more to find others.', { n, total })"
      :remove-label="(name) => t('Remove {name}', { name })"
      :chosen-text="(name) => t('{name} is chosen', { name })"
      :removed-text="(name) => t('{name} is removed', { name })"
      @search="ask"
      @focus="focused = true"
      @blur="focused = false"
      @update:model-value="(items) => emit('change', items.map((c) => c.value))"
    >
      <template #remove><GTIcon name="close" size="sm" aria-hidden="true" /></template>
    </GTItemPicker>
    <p role="status" class="rz-visually-hidden">{{ focused ? nothing : '' }}</p>
  </div>
</template>

<style scoped>
/* Holds the hidden text. */
.cp {
  position: relative;
}
</style>
