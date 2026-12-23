<script setup lang="ts">
// The file of an asset field: its name, and buttons that open the media library
// (US-R290) to choose or replace it, or clear it. The id stays the stored value.
import { GTAlert, GTButton, GTInput, GTModal, GTStack } from '@grundtone/vue'
import { needsAlt, pickAsset } from '~/utils/editor/assetPick'
import type { MediaAsset } from '~/utils/media'
import { track } from '~/utils/telemetry'

const props = defineProps<{
  modelValue: string
  disabled?: boolean
  /** The field asks for alt text. The project may ask for it everywhere. */
  requireAlt?: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [id: string] }>()

const { t } = useT()
const overlay = useMediaOverlay()
const { getAsset, listAssets, patchAsset } = useResonans()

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
  if (!a) return
  const projectRule = () => listAssets({ limit: 1 }).then((p) => p.rules.requireAlt)
  if (await needsAlt(a, !!props.requireAlt, projectRule)) {
    track('media.alt_required')
    Object.assign(ask, { asset: a, alt: '', tried: false, error: '', busy: false })
    return
  }
  use(a)
}
function use(a: MediaAsset) {
  name.value = a.filename
  emit('update:modelValue', a.id)
}

// An image without alt text, where it is required, is asked for it before it
// is used (US-R229). Alt text lives on the file, so it is saved there.
const ask = reactive({ asset: null as MediaAsset | null, alt: '', tried: false, error: '', busy: false })
async function saveAlt() {
  ask.tried = true
  if (!ask.asset || !ask.alt.trim()) return
  ask.busy = true
  ask.error = ''
  try {
    use(await patchAsset(ask.asset.id, { alt: ask.alt.trim() }))
    ask.asset = null
  } catch {
    ask.error = t('Could not save the alt text, try again')
  } finally {
    ask.busy = false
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
    <GTModal :open="!!ask.asset" :title="t('Describe the image')" :close-label="t('Close')" @update:open="(v: boolean) => { if (!v) ask.asset = null }">
      <GTStack as="form" @submit.prevent="saveAlt">
        <GTAlert v-if="ask.error" variant="error" role="alert">{{ ask.error }}</GTAlert>
        <p>{{ t('{name} has no alt text, and this field requires it.', { name: ask.asset?.filename ?? '' }) }}</p>
        <GTInput
          v-model="ask.alt"
          :label="t('Alt text')"
          name="alt"
          block
          required
          :help-text="t('What the image shows, for people who cannot see it. It is saved on the file.')"
          :error-text="ask.tried && !ask.alt.trim() ? t('Enter the alt text.') : ''"
        />
      </GTStack>
      <template #footer>
        <GTButton variant="outlined" @click="ask.asset = null">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" :loading="ask.busy" @click="saveAlt">{{ t('Use the image') }}</GTButton>
      </template>
    </GTModal>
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
