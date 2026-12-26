<script setup lang="ts">
// An image without alt text, where the field or the project requires it, is
// asked for it before it is used (US-R229). The answer is saved on the file.
import { GTAlert, GTButton, GTCheckbox, GTInput, GTModal, GTStack } from '@grundtone/vue'
import { type MediaAsset, needsAlt } from '~/utils/media'
import { track } from '~/utils/telemetry'

const { t } = useT()
const { listAssets, patchAsset } = useResonans()

const ask = reactive({ asset: null as MediaAsset | null, alt: '', decorative: false, tried: false, error: '', busy: false })
let answer: (a: MediaAsset | null) => void = () => {}

/** The files that may be used, each image asked about in turn. One the person
 *  cancels is left out. The project is only asked for its rule when that
 *  decides; without an answer the choice goes on, since the API checks again
 *  when the draft is saved. */
async function accept(files: MediaAsset[], fieldRule: boolean): Promise<MediaAsset[]> {
  if (!files.some(needsAlt)) return files
  const required = fieldRule || (await listAssets({ limit: 1 }).then((p) => p.rules.requireAlt, () => false))
  if (!required) return files
  const accepted: MediaAsset[] = []
  for (const a of files) {
    const ready = needsAlt(a) ? await describe(a) : a
    if (ready) accepted.push(ready)
  }
  return accepted
}
defineExpose({ accept })

function describe(asset: MediaAsset): Promise<MediaAsset | null> {
  track('media.alt_required')
  Object.assign(ask, { asset, alt: '', decorative: false, tried: false, error: '', busy: false })
  return new Promise((resolve) => (answer = resolve))
}
function close(a: MediaAsset | null) {
  ask.asset = null
  answer(a)
}

async function save() {
  ask.tried = true
  const alt = ask.alt.trim()
  if (!ask.asset || (!alt && !ask.decorative)) return
  ask.busy = true
  ask.error = ''
  try {
    close(await patchAsset(ask.asset.id, ask.decorative ? { decorative: true } : { alt }))
  } catch {
    ask.error = t('Could not save the alt text, try again')
  } finally {
    ask.busy = false
  }
}
</script>

<template>
  <GTModal :open="!!ask.asset" :title="t('Describe the image')" @update:open="(v: boolean) => !v && close(null)">
    <GTStack as="form" @submit.prevent="save">
      <GTAlert v-if="ask.error" variant="error" role="alert">{{ ask.error }}</GTAlert>
      <p>{{ t('{name} has no alt text, and this field requires it.', { name: ask.asset?.filename ?? '' }) }}</p>
      <GTInput
        v-if="!ask.decorative"
        v-model="ask.alt"
        :label="t('Alt text')"
        name="alt"
        block
        required
        :help-text="t('What the image shows, for people who cannot see it. It is saved on the file.')"
        :error-text="ask.tried && !ask.alt.trim() ? t('Enter the alt text.') : ''"
      />
      <GTCheckbox v-model="ask.decorative" :label="t('No alt text needed')" :help-text="t('For an image that is only decoration. Screen readers skip it.')" />
    </GTStack>
    <template #footer>
      <GTButton variant="outlined" @click="close(null)">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" :loading="ask.busy" @click="save">{{ t('Use the image') }}</GTButton>
    </template>
  </GTModal>
</template>
