<script setup lang="ts">
// The projects overview (US-R100, US-R023): the open organisation's projects
// as windows on the desk. A click opens the project in the editor. A normal
// page, not an overlay: no project is open here.
import { GTAlert, GTButton, GTCard, GTIcon, GTInput, GTSelect } from '@grundtone/vue'
import { sortProjects, summaryLines, type ProjectSort, type ProjectSummary } from '~/utils/projects'
import { DEV_ORG_ID, disabledNote, projectRoleLabel, type WorkspaceProject } from '~/utils/workspace'

const { t, ago } = useT()
const shell = useShell()
const ws = useWorkspace()
const { enter } = useArrival()

// Arriving here leaves any open project, so the menu bar shows the
// organisation's pages and the switchers name no project.
onMounted(() => {
  if (ws.projectOpen.value) ws.leaveProject()
})

// What the cards say beside the name. Without it, or in dev mode, they are
// shown with the name alone.
const summaries = ref<ReadonlyMap<string, ProjectSummary>>(new Map())
watch(
  () => [ws.org.value?.id, ws.org.value?.disabled || ws.org.value?.needsSecondStep] as const,
  async ([id, closed]) => {
    summaries.value = new Map()
    if (!id || id === DEV_ORG_ID || closed) return
    const found = await useOrganisations().summaries(id).catch(() => null)
    if (found && id === ws.org.value?.id) summaries.value = found
  },
  { immediate: true },
)
/** Projects being copied are followed until they are ready (US-R319). */
const copying = computed(() => ws.orgs.value.some((o) => o.projects.some((p) => p.copying)))
const follow = useFollow(async () => {
  await ws.loadMe()
  return copying.value
})
watch(copying, (some) => some && follow(), { immediate: true })
const lines = (p: WorkspaceProject) => {
  if (p.copying) return [t('Copying, {percent} %', { percent: p.copying.percent })]
  const s = summaries.value.get(p.id)
  return s ? summaryLines(t, ago, s) : []
}

const sort = ref<ProjectSort>('updated')
const sorts = computed(() => [
  { value: 'updated', label: t('Last updated') },
  { value: 'name', label: t('Name') },
])
const q = ref('')
const projects = computed(() => {
  const needle = q.value.trim().toLocaleLowerCase()
  const list = ws.org.value?.projects ?? []
  return sortProjects(needle ? list.filter((p) => p.name.toLocaleLowerCase().includes(needle)) : list, sort.value, summaries.value)
})
const count = computed(() => ws.org.value?.projects.length ?? 0)

function open(p: WorkspaceProject) {
  void ws.openProject(p)
}
</script>

<template>
  <div class="rz-desk__page">
    <GTCard variant="window" :title="ws.org.value?.name || t('Projects')" class="rz-win">
      <div class="ov__head">
        <div>
          <h1 class="ov__h">{{ t('Projects') }}</h1>
          <p v-if="ws.org.value" class="ov__sub">
            {{ ws.org.value?.name }} ·
            {{ count === 1 ? t('{n} project', { n: count }) : t('{n} projects', { n: count }) }}
          </p>
        </div>
        <GTButton v-if="ws.canCreateProject.value && !ws.org.value?.needsSecondStep" variant="primary" size="sm" @click="shell.newProject()">
          <GTIcon name="plus" size="sm" />
          {{ t('New project') }}
        </GTButton>
      </div>

      <GTAlert v-if="ws.meError.value" variant="error" class="ov__alert">
        {{ t('Could not load your projects. Try again.') }}
        <GTButton variant="link" size="sm" @click="enter()">{{ t('Try again') }}</GTButton>
      </GTAlert>

      <!-- Only once it is known: a first sign-in may be joining one (US-R020). -->
      <template v-else-if="ws.me.value && !ws.orgs.value.length">
        <p class="ov__empty">{{ t('An organisation holds projects and the people who work on them') }}.</p>
        <template v-if="ws.canCreateOrg.value">
          <p class="ov__empty">{{ t('You are not in an organisation yet. Create one, or ask an admin to invite you.') }}</p>
          <GTButton variant="secondary" size="sm" @click="shell.openDialog('new-organisation')">{{ t('New organisation') }}</GTButton>
        </template>
        <p v-else class="ov__empty">{{ t('You are not in an organisation yet. Ask the administrator of this installation to let you in.') }}</p>
      </template>

      <GTAlert v-else-if="ws.org.value?.disabled" variant="warning" class="ov__alert">{{ disabledNote(t, ws.org.value.name) }}</GTAlert>

      <ShellSecondStepNotice v-else-if="ws.org.value?.needsSecondStep" class="ov__alert" />

      <template v-else-if="ws.orgs.value.length">
        <div v-if="count > 1" class="ov__find">
          <GTInput v-model="q" type="search" :label="t('Search projects')" :placeholder="t('Search')" block class="ov__search" />
          <GTSelect v-model="sort" placeholder="" name="sort" :label="t('Sort by')" :options="sorts" />
        </div>
        <div class="ov__grid">
          <GTCard
            v-for="p in projects"
            :key="p.id"
            variant="window"
            nav
            href="/content"
            :title="p.name"
            class="ov__card"
            @click.prevent="open(p)"
          >
            <span v-for="line in lines(p)" :key="line" class="ov__line">{{ line }}</span>
            <span v-if="p.role" class="ov__role">{{ projectRoleLabel(t, p.role) }}<template v-if="p.via === 'organisation'"> · {{ t('through the organisation') }}</template></span>
          </GTCard>
          <button v-if="ws.canCreateProject.value" type="button" class="ov__new" @click="shell.newProject()">
            <GTIcon name="plus" size="sm" />
            {{ t('New project') }}
          </button>
        </div>
        <p v-if="ws.org.value?.role === 'member' && !count" class="ov__empty">
          {{ t('You have no access to a project here yet.') }} <OrganisationContacts work :org-id="ws.org.value.id" />
        </p>
        <p v-if="q && !projects.length" class="ov__empty">{{ t('No projects match the search.') }}</p>
      </template>
    </GTCard>
  </div>
</template>

<style scoped>
.ov__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}
.ov__h {
  margin: 0;
  font-size: 22px;
  line-height: 28px;
  font-weight: 500;
  color: var(--rz-text);
}
.ov__sub {
  margin: 0;
  color: var(--rz-text-muted);
}
.ov__alert,
.ov__find {
  margin-top: 24px;
}
.ov__find {
  display: flex;
  flex-wrap: wrap;
  align-items: end;
  gap: 16px;
}
.ov__search {
  flex: 1 1 220px;
}
.ov__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(256px, 1fr));
  gap: 16px;
  margin-top: 16px;
}
.ov__card {
  min-height: 142px;
  transition:
    transform var(--duration-fast) var(--ease-out),
    box-shadow var(--duration-fast) var(--ease-out);
}
.ov__card:hover {
  transform: translate(-1px, -1px);
}
/* The design's project card has no arrow; GTCard draws one on every nav card. */
.ov__card :deep(.gt-card__arrow) {
  display: none;
}
.ov__line {
  display: block;
  overflow-wrap: anywhere;
}
.ov__role {
  display: block;
  margin-top: 8px;
  font: 12px var(--rz-font-mono);
  color: var(--rz-text-muted);
}
.ov__new {
  min-height: 142px;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  border: 1px dashed var(--rz-ink);
  border-radius: 8px;
  background: transparent;
  color: var(--rz-text-muted);
  font: inherit;
  cursor: pointer;
}
.ov__new:hover {
  background: var(--rz-surface);
  color: var(--rz-text);
}
.ov__empty {
  margin: 24px 0 12px;
  color: var(--rz-text-muted);
}
</style>
