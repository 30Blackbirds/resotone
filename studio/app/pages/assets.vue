<script setup lang="ts">
// Assets (media library): the space's uploaded images and files. Uploads go to the
// Resotone asset API (Bunny/in-memory backend); everything is tenant-scoped (RLS).
const { t } = useT()
const { listAssets, uploadAsset } = useResonans()

const { data: assets, refresh, pending } = await useAsyncData('assets', () => listAssets())
const busy = ref(false)
const msg = ref('')
const fileInput = ref<HTMLInputElement | null>(null)

// New › Upload media and ⌘K › Upload media open Media and ask for the file
// picker (US-R276); the click that chose them still counts as the person's,
// so the browser shows the picker. The entry point goes with the upload.
const shell = useShell()
let entry: string = 'media'
function takeUploadRequest() {
  const req = shell.uploadRequest.value
  if (!req || !fileInput.value) return
  shell.uploadRequest.value = null
  entry = req
  fileInput.value.click()
}
watch(shell.uploadRequest, takeUploadRequest, { flush: 'post' })
onMounted(takeUploadRequest)

async function onPick(e: Event) {
  const file = (e.target as HTMLInputElement).files?.[0]
  if (!file) return
  track('media.upload_started', { entry })
  entry = 'media'
  busy.value = true
  msg.value = ''
  try {
    await uploadAsset(file)
    await refresh()
    msg.value = t('Uploaded: {name}', { name: file.name })
  } catch (err) {
    msg.value = t('Error: {message}', { message: (err as Error).message })
  } finally {
    busy.value = false
    if (fileInput.value) fileInput.value.value = ''
  }
}

function copyId(id: string) {
  navigator.clipboard?.writeText(id)
  msg.value = t('Asset id copied')
}

function kb(n: number) {
  return n > 1_048_576 ? `${(n / 1_048_576).toFixed(1)} MB` : `${Math.max(1, Math.round(n / 1024))} KB`
}
</script>

<template>
  <div style="max-width: 880px">
    <div style="display: flex; justify-content: space-between; align-items: center; margin-bottom: 6px">
      <h1 style="margin: 0; font-size: 32px; font-weight: 600">{{ t('Assets') }}</h1>
      <div style="display: flex; gap: 10px; align-items: center">
        <span class="rz-field__hint">{{ msg }}</span>
        <button class="rz-btn rz-btn--primary" :disabled="busy" @click="fileInput?.click()">
          {{ busy ? t('Uploading…') : t('+ Upload') }}
        </button>
        <input ref="fileInput" type="file" style="display: none" @change="onPick" />
      </div>
    </div>
    <p class="rz-field__hint" style="margin: 0 0 18px">
      {{ t('Images and files for this space, referenced from image and download blocks by asset id.') }}
    </p>

    <p v-if="pending" class="rz-field__hint">{{ t('Fetching…') }}</p>
    <p v-else-if="!assets?.length" class="rz-field__hint">{{ t('No assets yet. Upload the first one.') }}</p>

    <div class="as__grid">
      <div v-for="a in assets || []" :key="a.id" class="as__card">
        <div class="as__thumb">
          <img v-if="a.kind === 'image'" :src="a.url" :alt="a.filename" loading="lazy" />
          <span v-else class="as__fileic">▤</span>
        </div>
        <div class="as__meta">
          <div class="as__name" :title="a.filename">{{ a.filename }}</div>
          <div class="as__sub">
            {{ a.kind }} · {{ kb(a.sizeBytes) }}<template v-if="a.width"> · {{ a.width }}×{{ a.height }}</template>
          </div>
          <button type="button" class="as__copy" @click="copyId(a.id)">{{ t('Copy id') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.as__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 14px;
}
.as__card {
  background: var(--rz-raised, #fff);
  border: 1px solid var(--rz-border, #dee2e6);
  border-radius: 10px;
  overflow: hidden;
}
.as__thumb {
  height: 110px;
  background: var(--rz-surface-2, #ece9e2);
  display: grid;
  place-items: center;
  overflow: hidden;
}
.as__thumb img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
.as__fileic {
  font-size: 26px;
  color: var(--rz-text-muted, #5c636a);
}
.as__meta {
  padding: 10px 12px;
}
.as__name {
  font-size: 12.5px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.as__sub {
  font-size: 11px;
  color: var(--rz-text-muted, #5c636a);
  margin: 2px 0 6px;
}
.as__copy {
  font-size: 11px;
  background: none;
  border: 1px solid var(--rz-border, #dee2e6);
  border-radius: 5px;
  padding: 2px 8px;
  cursor: pointer;
  color: var(--rz-text-muted, #5c636a);
  font-family: inherit;
}
.as__copy:hover {
  color: var(--rz-primary, #dc3545);
  border-color: var(--rz-primary, #dc3545);
}
</style>
