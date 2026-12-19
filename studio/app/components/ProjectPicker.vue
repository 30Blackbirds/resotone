<script setup lang="ts">
// The signed-in person's projects, by organisation (GET /api/v1/me). The pick is
// sent as X-Resotone-Project by useResonans; "" goes back to the token's own
// project. The schema reloads on its own: app.vue watches the active space.
import { GTSelect } from '@grundtone/vue'
import type { Me } from '~/composables/useResonans'
import { pickedProject, projectOptions } from '~/utils/projects'

const props = defineProps<{ me: Me | null | undefined }>()
const { t } = useT()
const { projectId, pickProject } = useSpaces()
const options = computed(() => projectOptions(props.me, t('Default project')))

function onPick(value: string) {
  pickProject(pickedProject(props.me, value))
}
</script>

<template>
  <GTSelect
    class="project-picker"
    size="sm"
    placeholder=""
    :label="t('Project')"
    :model-value="projectId"
    :options="options"
    @update:model-value="onPick"
  />
</template>

<style scoped>
/* The rail is dark whatever the theme: grundtone's tokens, pointed at its own. */
.project-picker {
  --color-text: var(--rz-rail-text);
  --color-text-secondary: var(--rz-rail-text-muted);
  --color-background: var(--rz-rail-raised);
  --color-border-medium: var(--rz-rail-border);
  width: 100%;
  min-width: 0;
}
</style>
