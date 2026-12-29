<script setup lang="ts">
// How much of the allowed length a text takes, under the box it is typed in
// (US-R223). Too long is said in words and nothing is cut: it can be saved, and
// blocks publishing.
//
// The parent names the box by `id` in its aria-describedby: that reads the
// limit once. The count itself is read when typing pauses, not at every key.
//
// Of our own because GTInput has no count, and GTTextarea counts UTF-16 units
// (an emoji is two) and reads the count aloud at every key.
import { debounce } from '@grundtone/utils'

const props = defineProps<{ id: string; value: string; max: number }>()
const { t } = useT()

/** Code points, as the API counts them (internal/schema/rules.go). */
const count = computed(() => [...props.value].length)
const over = computed(() => Math.max(0, count.value - props.max))
const line = computed(() =>
  over.value ? t('{n} of {max} characters, {over} too many', { n: count.value, max: props.max, over: over.value }) : t('{n} of {max} characters', { n: count.value, max: props.max }),
)

const spoken = ref('')
const speak = debounce(() => (spoken.value = line.value), 1000)
/** Another language or an undo changes the count too, but nobody is typing. */
const typing = () => document.activeElement?.getAttribute('aria-describedby')?.split(' ').includes(props.id)
watch(line, () => {
  if (typing()) speak()
})
onBeforeUnmount(() => speak.cancel())
</script>

<template>
  <div class="tc">
    <p class="rz-field__hint tc__line" :class="{ 'tc__line--over': over }">{{ line }}</p>
    <span :id="id" hidden>{{ t('At most {n} characters', { n: max }) }}</span>
    <span class="rz-visually-hidden" role="status">{{ spoken }}</span>
  </div>
</template>

<style scoped>
.tc {
  position: relative;
}
.tc__line {
  margin-bottom: 0;
  font-variant-numeric: tabular-nums;
}
.tc__line--over {
  color: var(--rz-danger);
  font-weight: 600;
}
</style>
