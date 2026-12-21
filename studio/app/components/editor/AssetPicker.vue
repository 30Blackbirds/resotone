<script setup lang="ts">
// The file of an asset field: its name, and buttons that open the media library
// (US-R290) to choose or replace it, or clear it. The id stays the stored value.
import { GTButton } from '@grundtone/vue'
import { pickAsset } from '~/utils/editor/assetPick'

const props = defineProps<{ modelValue: string; disabled?: boolean }>()
const emit = defineEmits<{ 'update:modelValue': [id: string] }>()

const { t } = useT()
const overlay = useMediaOverlay()
const { getAsset } = useResonans()

// The name shown for the current id; the id itself when the file cannot be read.
const name = ref('')
watch(
  () => props.modelValue,
  async (id) => {
    name.value = id
    if (!id) return
    try {
      const a = await getAsset(id)
      if (props.modelValue === id) name.value = a.filename
    } catch {
      // A missing or binned file keeps its id on screen, so nothing is hidden.
    }
  },
  { immediate: true },
)

async function choose() {
  const a = await pickAsset((o) => overlay.open(o), props.modelValue)
  if (a) {
    name.value = a.filename
    emit('update:modelValue', a.id)
  }
}
</script>

<template>
  <div class="ap">
    <span class="ap__name" :class="{ 'ap__name--empty': !modelValue }">{{ modelValue ? name : t('No file chosen') }}</span>
    <GTButton size="sm" variant="secondary" :disabled="disabled" @click="choose">
      {{ modelValue ? t('Replace file') : t('Choose a file') }}
    </GTButton>
    <GTButton v-if="modelValue" size="sm" variant="link" :disabled="disabled" @click="emit('update:modelValue', '')">
      {{ t('Remove') }}
    </GTButton>
  </div>
</template>

<style scoped>
.ap {
  display: flex;
  align-items: center;
  gap: 8px;
}
.ap__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ap__name--empty {
  color: var(--rz-text-muted);
}
</style>
