<script setup lang="ts">
// The signed-in person's projects, by organisation (GET /api/v1/me). The pick is
// sent as X-Resotone-Project by useResonans; "" goes back to the token's own
// project. The schema reloads on its own: app.vue watches the active space.
import type { Me } from '~/composables/useResonans'
import { isGroup, pickedProject, projectOptions } from '~/utils/projects'

const props = defineProps<{ me: Me | null | undefined }>()
const { t } = useT()
const { projectId, pickProject } = useSpaces()
const options = computed(() => projectOptions(props.me, t('Default project')))

function onPick(e: Event) {
  pickProject(pickedProject(props.me, (e.target as HTMLSelectElement).value))
}
</script>

<template>
  <label class="project-picker">
    <span class="project-picker__label">{{ t('Project') }}</span>
    <select :value="projectId" @change="onPick">
      <template v-for="o in options" :key="o.label">
        <optgroup v-if="isGroup(o)" :label="o.label">
          <option v-for="p in o.options" :key="p.value" :value="p.value">{{ p.label }}</option>
        </optgroup>
        <option v-else :value="o.value">{{ o.label }}</option>
      </template>
    </select>
  </label>
</template>

<style scoped>
/* The rail is dark whatever the theme, so the select takes the rail's colours. */
.project-picker {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  color: var(--rz-rail-text);
  font-size: 13px;
}
.project-picker__label {
  color: var(--rz-rail-text-muted);
}
.project-picker select {
  width: 100%;
  min-width: 0;
  background: var(--rz-rail-raised);
  color: inherit;
  border: 1px solid var(--rz-rail-border);
  border-radius: var(--rz-radius-sm);
  padding: 4px 6px;
  font: inherit;
}
.project-picker select:focus-visible {
  outline: 2px solid var(--rz-primary);
  outline-offset: 1px;
}
</style>
