<script setup lang="ts">
// The tags of a page, in Info (US-R127): added from the project's tags and
// taken off again, live at once. Whoever may not change them reads them, and
// without tags there is nothing here for them.
import { GTSelect, GTTag } from '@grundtone/vue'
import { useProjectTags } from '~/composables/useProjectTags'

const props = defineProps<{
  tags: string[]
  canEdit: boolean
  /** Changing them would change what visitors see, and that is not theirs. */
  needsPublisher?: boolean
  busy?: boolean
}>()
const emit = defineEmits<{ change: [tags: string[]] }>()
const { t } = useT()
const { tags: all, labelOf } = useProjectTags()

const mayChange = computed(() => props.canEdit && !props.needsPublisher)
const free = computed(() => all.value.filter((x) => !props.tags.includes(x.name)).map((x) => ({ value: x.name, label: x.label || x.name })))
const shown = computed(() => props.tags.length > 0 || (mayChange.value && free.value.length > 0))
</script>

<template>
  <div v-if="shown" class="tf" role="group" :aria-label="t('Tags')">
    <span class="tf__label" aria-hidden="true">{{ t('Tags') }}</span>
    <ul v-if="tags.length" class="tf__list">
      <li v-for="name in tags" :key="name">
        <GTTag
          :label="labelOf(name)"
          size="sm"
          :dismissible="mayChange"
          :disabled="busy"
          :remove-label="(label: string) => t('Remove the tag {name}', { name: label })"
          @dismiss="emit('change', tags.filter((x) => x !== name))"
        />
      </li>
    </ul>
    <GTSelect
      v-if="mayChange && free.length"
      model-value=""
      :label="t('Add a tag')"
      :placeholder="t('Choose a tag')"
      size="sm"
      :disabled="busy"
      :options="free"
      :help-text="t('Tags are live at once, also on a published page.')"
      @update:model-value="(name: string) => name && emit('change', [...tags, name])"
    />
    <p v-else-if="canEdit && needsPublisher" class="tf__hint">{{ t('A publisher changes the tags of a published page: they are live at once.') }}</p>
  </div>
</template>

<style scoped>
.tf { display: flex; flex-direction: column; gap: 8px; }
.tf__label { font-size: 14px; font-weight: 600; }
.tf__list { display: flex; flex-wrap: wrap; gap: 4px; list-style: none; margin: 0; padding: 0; }
.tf__hint { margin: 0; font-size: 12px; color: var(--rz-text-muted); }
</style>
