<script setup lang="ts">
// A file as an asset field shows it (US-R119, US-R290): its picture, name and
// alt text. The alt text is the file's own; content from before that may keep
// one beside the image, which is shown, and can be moved to the file.
import { GTAlert, GTButton, GTIcon } from '@grundtone/vue'
import { assetIdOf, ownAltOf, ownAltPatch, ownAltText } from '~/utils/editor/assetValue'
import type { MediaAsset } from '~/utils/media'
import { errorStatus } from '~/utils/shell'

const props = defineProps<{
  value: unknown
  /** The file, when the field has it already. */
  asset?: MediaAsset
  disabled?: boolean
}>()
const emit = defineEmits<{ 'update:value': [id: string]; loaded: [MediaAsset]; /** The file is in the bin or gone. */ missing: [] }>()
const { t } = useT()
const { getAsset, patchAsset } = useResonans()
const { info } = useInstallation()

const id = computed(() => assetIdOf(props.value))
const file = shallowRef<MediaAsset | null>(null)
watch(
  [id, () => props.asset],
  async ([now, given]) => {
    file.value = given ?? null
    if (!now || given) return
    try {
      const a = await getAsset(now)
      if (id.value === now) {
        file.value = a
        emit('loaded', a)
        if (a.deletedAt) emit('missing')
      }
    } catch (e) {
      // A missing file keeps its id on screen, so nothing is hidden.
      if (id.value === now && errorStatus(e) === 404) emit('missing')
    }
  },
  { immediate: true },
)
const picture = useAssetPictures(() => (file.value ? [file.value] : []))
const src = computed(() => file.value && picture(file.value))

const main = computed(() => info.value?.defaultLocale ?? '')
const ownAlt = computed(() => ownAltOf(props.value))
const altLine = computed(() => {
  if (ownAlt.value) return t('Alt text for this place only: {alt}', { alt: ownAltText(ownAlt.value, main.value) })
  const a = file.value
  if (a?.kind !== 'image') return ''
  return a.decorative ? t('No alt text needed') : a.alt || t('No alt text')
})
const fileHasAlt = computed(() => !!file.value && (file.value.decorative || !!file.value.alt))

const failed = ref(false)
async function moveToFile() {
  failed.value = false
  try {
    file.value = await patchAsset(id.value, ownAltPatch(ownAlt.value!, main.value))
    emit('loaded', file.value)
    emit('update:value', id.value)
  } catch {
    failed.value = true
  }
}
</script>

<template>
  <div class="ac">
    <span class="ac__pic">
      <img v-if="src" :src="src" alt="" />
      <GTIcon v-else name="file" size="md" />
    </span>
    <div class="ac__text">
      <span class="ac__name">{{ file?.filename ?? id }}</span>
      <span v-if="altLine" class="ac__alt">{{ altLine }}</span>
      <template v-if="ownAlt && file && !disabled">
        <GTButton v-if="fileHasAlt" type="button" size="sm" variant="link" @click="emit('update:value', id)">{{ t('Use the alt text of the file') }}</GTButton>
        <GTButton v-else type="button" size="sm" variant="link" @click="moveToFile">{{ t('Save this alt text on the file') }}</GTButton>
      </template>
      <GTAlert v-if="failed" variant="error" role="alert">{{ t('Could not save the alt text, try again') }}</GTAlert>
    </div>
  </div>
</template>

<style scoped>
.ac {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.ac__pic {
  flex: none;
  display: grid;
  place-items: center;
  width: 56px;
  height: 56px;
  overflow: hidden;
  border-radius: var(--rz-radius-sm);
  background: var(--rz-bg-subtle);
  color: var(--rz-text-muted);
}
.ac__pic img {
  width: 100%;
  height: 100%;
  object-fit: contain;
}
.ac__text {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  min-width: 0;
}
.ac__name,
.ac__alt {
  max-width: 100%;
  overflow-wrap: anywhere;
}
.ac__alt {
  font-size: 12px;
  color: var(--rz-text-muted);
}
</style>
