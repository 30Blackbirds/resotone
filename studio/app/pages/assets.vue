<script setup lang="ts">
// Media: the project's library. The body is <MediaLibrary>, which the shell's
// Media overlay will host too; this page keeps the /assets address working.
import { canEditMedia } from '~/utils/media'
import { projectRole } from '~/utils/projects'

const { t } = useT()
const api = useResonans()
const auth = useAuth()
const { projectId } = useSpaces()

// The role decides what the library offers; the server decides what it allows.
// Without login (development mode), or for the token's own project, which
// /me does not list, the library offers every change and the server refuses
// what the role does not allow.
const canEdit = ref(true)
onMounted(async () => {
  if (!auth.enabled.value || !projectId.value) return
  try {
    const role = projectRole(await api.me(), projectId.value)
    if (role) canEdit.value = canEditMedia(role)
  } catch {
    // keep the default; the server still decides
  }
})
</script>

<template>
  <div>
    <h1 style="margin: 0 0 16px; font-size: 32px; font-weight: 600">{{ t('Media') }}</h1>
    <MediaLibrary :can-edit="canEdit" />
  </div>
</template>
