<script setup lang="ts">
// The Media overlay's body (US-R270-R290): the media library, browsing, or
// choosing files for whoever awaits useMediaOverlay().open(). New › Upload
// media and Go to › Upload media (US-R276) open its file picker.
import MediaLibrary from '~/components/media/MediaLibrary.vue'
import { canEditMedia, canPurgeMedia } from '~/utils/media'

const shell = useShell()
const ws = useWorkspace()
const media = useMediaOverlay()
const library = ref<InstanceType<typeof MediaLibrary> | null>(null)

// The role decides what the library offers; the server decides what it
// allows. In development mode there is no role, so everything is offered.
const canEdit = computed(() => !ws.role.value || canEditMedia(ws.role.value))
const canPurge = computed(() => !ws.role.value || canPurgeMedia(ws.role.value))

// The folder last open in this project: an upload from New or Go to lands
// there (US-R276).
const folder = useState<string | null>(`media-folder:${ws.project.value?.id ?? ''}`, () => null)

// Activity leads to a folder or a file: the address names it.
const { tab, field } = useRoute().query
if (typeof tab === 'string') folder.value = tab

// One upload entry (US-R276): the request waits until the library is there.
watch(
  [() => shell.uploadRequest.value, library],
  ([entry, lib]) => {
    if (!entry || !lib) return
    shell.uploadRequest.value = null
    lib.pickFiles()
    track('media.upload_started', { entry })
  },
  { flush: 'post', immediate: true },
)
</script>

<template>
  <MediaLibrary
    ref="library"
    v-model:folder="folder"
    :mode="media.state.open ? 'choose' : 'browse'"
    :kinds="media.state.options.kinds"
    :multiple="media.state.options.multiple"
    :start-upload="media.state.options.startUpload"
    :can-edit="canEdit"
    :can-purge="canPurge"
    :file="typeof field === 'string' ? field : undefined"
    @choose="media.choose"
    @cancel="media.cancel"
  />
</template>
