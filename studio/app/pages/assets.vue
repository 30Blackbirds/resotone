<script setup lang="ts">
// Media at its own address: the library the shell's Media overlay also
// hosts, kept so /assets links keep working.
import { canEditMedia, canPurgeMedia } from '~/utils/media'

const { t } = useT()
const ws = useWorkspace()
// In development mode there is no role, so everything is offered; the server
// still decides.
const canEdit = computed(() => !ws.role.value || canEditMedia(ws.role.value))
const canPurge = computed(() => !ws.role.value || canPurgeMedia(ws.role.value))
</script>

<template>
  <div>
    <h1 style="margin: 0 0 16px; font-size: 32px; font-weight: 600">{{ t('Media') }}</h1>
    <MediaLibrary :can-edit="canEdit" :can-purge="canPurge" />
  </div>
</template>
