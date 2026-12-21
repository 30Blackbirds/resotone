<script setup lang="ts">
// A stand-in host for choosing files (US-R290) until the shell's Media overlay
// hosts <MediaLibrary mode="choose"> itself. Mount it once; any code then
// awaits useMediaOverlay().open({ kind, multiple }). Field wiring is not here.
import { GTModal } from '@grundtone/vue'

defineProps<{ canEdit?: boolean }>()
const overlay = useMediaOverlay()
const { t } = useT()
</script>

<template>
  <GTModal :open="overlay.state.open" :title="t('Choose a file')" @update:open="(v: boolean) => !v && overlay.cancel()">
    <MediaLibrary
      v-if="overlay.state.open"
      mode="choose"
      :kind="overlay.state.options.kind"
      :multiple="overlay.state.options.multiple"
      :start-upload="overlay.state.options.startUpload"
      :can-edit="canEdit"
      @choose="overlay.choose"
      @cancel="overlay.cancel"
    />
  </GTModal>
</template>
