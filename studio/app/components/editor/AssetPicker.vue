<script setup lang="ts">
// The file of an asset field: its picture, name and alt text, and buttons that
// open the media library (US-R290) to choose or replace it, or clear it. The
// value is the file's id; an older {asset, alt} is read too.
import { GTButton } from '@grundtone/vue'
import AltPrompt from '~/components/editor/AltPrompt.vue'
import AssetCard from '~/components/editor/AssetCard.vue'
import { assetIdOf } from '~/utils/editor/assetValue'
import type { FileKind, MediaAsset } from '~/utils/media'
import { track } from '~/utils/telemetry'

const props = defineProps<{
  modelValue: unknown
  disabled?: boolean
  /** The field asks for alt text. The project may ask for it everywhere. */
  requireAlt?: boolean
  /** The kinds the field takes; none is any. */
  kinds?: FileKind[]
}>()
const emit = defineEmits<{ 'update:modelValue': [id: string] }>()

const { t } = useT()
const overlay = useMediaOverlay()
const prompt = useTemplateRef<InstanceType<typeof AltPrompt>>('prompt')

const id = computed(() => assetIdOf(props.modelValue))
const chosen = shallowRef<MediaAsset>()

async function choose() {
  // A field with no file opens straight on the upload.
  const picked = await overlay.open({ kinds: props.kinds, startUpload: !id.value })
  const [a] = await prompt.value!.accept(picked ?? [], !!props.requireAlt)
  if (!a) return
  track('editor.asset_picked', { files: 1 })
  chosen.value = a
  emit('update:modelValue', a.id)
}
</script>

<template>
  <div class="ap">
    <AssetCard v-if="id" class="ap__file" :value="modelValue" :asset="chosen?.id === id ? chosen : undefined" :disabled="disabled" @update:value="emit('update:modelValue', $event)" />
    <span v-else class="ap__file ap__file--empty">{{ t('No file chosen') }}</span>
    <GTButton type="button" size="sm" variant="secondary" :disabled="disabled" @click="choose">
      {{ id ? t('Replace file') : t('Choose a file') }}
    </GTButton>
    <GTButton type="button" v-if="id" size="sm" variant="link" :disabled="disabled" @click="emit('update:modelValue', '')">
      {{ t('Remove') }}
    </GTButton>
    <AltPrompt ref="prompt" />
  </div>
</template>

<style scoped>
.ap {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.ap__file {
  flex: 1 1 200px;
}
.ap__file--empty {
  color: var(--rz-text-muted);
}
</style>
