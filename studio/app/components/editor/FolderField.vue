<script setup lang="ts">
// Which folder a page is in: the same field in New document, "Move to folder"
// and Info (US-R111, US-R123).
import { GTSelect } from '@grundtone/vue'
import { usePageFolders } from '~/composables/usePageFolders'
import { fullName } from '~/utils/editor/folders'

defineProps<{ label: string; helpText?: string; errorText?: string; disabled?: boolean }>()
const model = defineModel<string | null>({ required: true })
const { t, locale } = useT()
const { folders, ensure } = usePageFolders()
const unread = ref(false)
onMounted(() => ensure().catch(() => (unread.value = true)))

const options = computed(() => [
  { value: '', label: t('No folder') },
  ...folders.value.map((f) => ({ value: f.id, label: fullName(folders.value, f) })).sort((a, b) => a.label.localeCompare(b.label, locale.value)),
])
</script>

<template>
  <GTSelect
    :model-value="model ?? ''"
    :options="options"
    placeholder=""
    :label="label"
    :help-text="helpText"
    :error-text="errorText || (unread ? t('Could not load the folders') : '')"
    :disabled="disabled"
    @update:model-value="(v: string) => (model = v || null)"
  />
</template>
