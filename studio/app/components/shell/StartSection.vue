<script setup lang="ts">
// Getting started (US-R300 to US-R306), as an overlay: the steps that connect a
// site to the project, the same as a prompt for a coding agent, and the three
// steps of an editor. What it says is in utils/gettingStarted.ts, its code in
// utils/siteSnippets.ts. Opening it puts it back in the person's menu bar.
import { GTAlert, GTButton, GTCard, GTCheckbox, GTCodeBlock, GTIcon, GTSelect, GTSkeleton, GTStepper, GTTabPanel, GTTabs, useToast } from '@grundtone/vue'
import { AGENT_STEPS, agentButton, agentPrompt, developerSteps, editorSteps, isDone, resources, type StartView, type Step, type StepAction } from '~/utils/gettingStarted'
import { mayChange } from '~/utils/settingsPages'
import { installationUrl } from '~/utils/shell'
import { FRAMEWORKS, KITS, type Framework, type Snippet, type Source } from '~/utils/siteSnippets'

const { t } = useT()
const api = useResonans()
const shell = useShell()
const ws = useWorkspace()
const toast = useToast()
const installation = useInstallation()
const route = useRoute()
const guide = useGettingStarted()
const { state, view, canMark } = guide

// --- What the texts and the code are filled in with ---

const { data: project, error: projectError, refresh: readProject } = useAsyncData(`getting-started-${ws.project.value?.id ?? ''}`, async () => {
  const [languages, example, schema] = await Promise.all([api.languages(), api.examplePage(), api.schema()])
  await installation.load()
  if (!installation.info.value) throw new Error('no installation')
  return { languages, example, schema }
})
onMounted(async () => {
  await guide.load()
  if (state.value?.dismissed && (await guide.setDismissed(false))) track('getting_started.reopened')
  else track('getting_started.opened')
})

const framework = computed<Framework>(() => state.value?.framework || 'nuxt')
const source = computed<Source>(() => state.value?.source || 'new')
const contentTypes = computed(() => project.value?.schema.docTypes.filter((d) => !d.singleton).map((d) => d.type) ?? [])
const input = computed(() => {
  const { languages, example } = project.value!
  return {
    project: ws.project.value?.name ?? '',
    languages: languages.locales,
    role: ws.role.value,
    framework: framework.value,
    source: source.value,
    site: {
      url: installationUrl(installation.info.value),
      studio: window.location.origin,
      projectId: ws.project.value?.id ?? '',
      locale: example.locale,
      type: example.page?.type ?? contentTypes.value[0] ?? 'page',
      slug: example.page?.slug ?? 'home',
    },
  }
})
const ready = computed(() => !!state.value && (view.value === 'editors' || !!project.value))
const failed = computed(() => (guide.failed.value && !state.value) || (view.value !== 'editors' && !!projectError.value && !project.value))
async function retry() {
  await Promise.all([guide.load(), readProject()])
}

// --- Views ---

const views = computed<{ id: StartView; label: string }[]>(() => [
  { id: 'steps', label: t('Step by step') },
  { id: 'agent', label: t('With an agent') },
  { id: 'editors', label: t('For editors') },
])
const developer = computed(() => (project.value ? developerSteps(t, input.value) : []))
const editor = computed(() => editorSteps(t))
const counted = computed(() => (view.value === 'editors' ? editor.value : developer.value))
const steps = computed(() => counted.value.map((s, i) => ({ label: `${i + 1}. ${s.title}`, info: s.text, done: isDone(s, state.value?.done ?? []) })))
const done = computed(() => steps.value.filter((s) => s.done).length)
const prompt = computed(() =>
  agentPrompt({ ...input.value, contentTypes: contentTypes.value, components: project.value!.schema.blocks.map((b) => b.name) }),
)
const tiles = computed(() => resources(t, installation.info.value))
const sources = computed(() => [
  { value: 'new', label: t('New site') },
  { value: 'existing', label: t('Existing site') },
])

/** Our guide to the package, and the framework's own. */
const guides = computed(() => {
  const { name, guide, package: ours, packageGuide } = KITS[framework.value]
  return [
    { label: t('Guide to {name}', { name: ours ?? '' }), href: packageGuide },
    { label: t('{framework} guide', { framework: name }), href: guide },
  ].filter((g): g is typeof g & { href: string } => !!g.href)
})

// --- What can be done ---

function toggle(step: Step, on: boolean) {
  if (!step.id) return
  track('getting_started.step_toggled', { step: step.id, view: view.value })
  void guide.mark([step.id], on)
}
function chooseSource(value: string | number) {
  track('getting_started.source_chosen', { source: String(value) })
  void guide.choose({ source: value as Source })
}
function chooseFramework(value: Framework) {
  track('getting_started.framework_chosen', { framework: value })
  void guide.choose({ framework: value })
}
async function agentIsDone() {
  if (await guide.mark(AGENT_STEPS, true)) toast.success(t('Marked as done'))
}
async function dismiss() {
  if (!(await guide.setDismissed(true))) return
  track('getting_started.dismissed')
  await shell.closeOverlay()
  toast.info(t('Getting started is in the Help menu'))
}

const ACTIONS: Record<StepAction, () => unknown> = {
  components: () => shell.openSection('components'),
  // The page under the guide is the editor already, unless the project has none open.
  editor: () => (route.path === '/content' ? ws.openHome() : shell.closeOverlay()),
  media: () => shell.openSection('media'),
  preview: () => shell.openSection('settings', { tab: 'preview' }),
  webhook: () => (mayChange('webhooks', ws.role.value) ? shell.requestWebhook() : shell.openSection('settings', { tab: 'webhooks' })),
  members: () => shell.openSection('settings', { tab: 'members' }),
}

const codeCopied = (step: Step) => track('getting_started.code_copied', { step: step.id ?? 'project' })
const promptCopied = () => track('getting_started.prompt_copied')
const codeLabels = (s: Pick<Snippet, 'title'>) => ({
  label: s.title,
  copyLabel: t('Copy {name}', { name: s.title }),
  copyText: t('Copy'),
  copiedLabel: t('Copied'),
  copiedText: t('Copied'),
  failedText: t('Could not copy, select the text'),
})
</script>

<template>
  <div class="st">
    <div class="st__head">
      <div>
        <h2 class="st__title">{{ t('Connect a site to {project}', { project: ws.project.value?.name ?? '' }) }}</h2>
        <p v-if="ready" class="st__muted" role="status">{{ t('{n} of {all} done', { n: done, all: counted.length }) }}</p>
      </div>
      <GTButton variant="link" size="sm" @click="dismiss">{{ t('Dismiss') }}</GTButton>
    </div>

    <GTTabs v-model="view" :tabs="views" :aria-label="t('Getting started')">
      <div v-if="view !== 'editors' && ready" class="st__choices">
        <GTSelect class="st__source" size="sm" placeholder="" :aria-label="t('Kind of site')" :model-value="source" :options="sources" @update:model-value="chooseSource" />
        <div class="st__frameworks" role="group" :aria-label="t('Framework')">
          <button v-for="f in FRAMEWORKS" :key="f" type="button" class="rz-mi" :class="{ on: framework === f }" :aria-pressed="framework === f" @click="chooseFramework(f)">
            {{ f === 'other' ? t('Other') : KITS[f].name }}
          </button>
        </div>
        <div v-if="guides.length" class="st__guides">
          <a v-for="g in guides" :key="g.href" class="st__guide" :href="g.href" target="_blank" rel="noopener noreferrer">{{ g.label }} <GTIcon name="external-link" size="sm" /></a>
        </div>
      </div>

      <GTTabPanel v-for="v in views" :id="v.id" :key="v.id">
        <template v-if="v.id === view">
          <GTAlert v-if="failed" variant="error" role="alert">
            {{ t('Could not read the project, try again') }}
            <GTButton variant="secondary" size="sm" @click="retry">{{ t('Try again') }}</GTButton>
          </GTAlert>
          <div v-else-if="!ready" role="status" aria-busy="true">
            <span class="rz-visually-hidden">{{ t('Loading…') }}</span>
            <GTSkeleton v-for="n in 4" :key="n" class="st__waiting" shape="block" height="72px" />
          </div>

          <div v-else-if="view === 'agent'" class="st__agent">
            <h3 class="st__name">{{ t('Paste this into your coding agent') }}</h3>
            <p class="st__muted">{{ t('Start the agent in the folder where the site lives or should live') }}</p>
            <GTAlert v-if="!contentTypes.length" variant="warning" class="st__notice">
              {{ t('Define a content type first') }}
              <GTButton variant="secondary" size="sm" @click="ACTIONS.components()">{{ t('Open Components') }}</GTButton>
            </GTAlert>
            <GTCodeBlock class="st__code st__prompt" :code="prompt" v-bind="codeLabels({ title: t('Prompt') })" @copied="promptCopied" />
            <GTButton v-if="canMark" variant="primary" @click="agentIsDone">{{ agentButton(t, developer) }}</GTButton>
          </div>

          <GTStepper v-else class="st__steps" expanded :steps="steps" :done-label="t('Done')" :not-done-label="t('Not done')">
            <template #step="{ step, index }">
              <template v-for="s in [counted[index]!]" :key="s.id ?? 'project'">
                <GTCheckbox
                  :model-value="step.done"
                  :label="t('Done')"
                  :aria-label="t('Done: {step}', { step: s.title })"
                  :disabled="!s.id || !canMark"
                  @update:model-value="(on: boolean) => toggle(s, on)"
                />
                <div class="st__do">
                  <GTCodeBlock v-for="c in s.code" :key="c.title + c.code" class="st__code" :code="c.code" :language="c.language" v-bind="codeLabels(c)" @copied="codeCopied(s)" />
                  <GTButton v-if="s.action" variant="secondary" size="sm" @click="ACTIONS[s.action.id]()">{{ s.action.label }}</GTButton>
                </div>
              </template>
            </template>
          </GTStepper>
        </template>
      </GTTabPanel>
    </GTTabs>

    <template v-if="tiles.length">
      <h2 class="st__resources">{{ t('Resources') }}</h2>
      <div class="st__tiles">
        <GTCard v-for="r in tiles" :key="r.id" nav external :href="r.href" :title="r.title" :heading-level="3" variant="bordered">
          {{ r.text }}
        </GTCard>
      </div>
    </template>
  </div>
</template>

<style scoped>
.st {
  max-width: 1040px;
  margin: 0 auto;
}
.st__head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  margin-bottom: 16px;
}
.st__title {
  margin: 0;
  font-size: 20px;
  font-weight: 600;
}
.st__name {
  margin: 0 0 4px;
  font-size: 15px;
  font-weight: 600;
}
.st__muted {
  margin: 0 0 8px;
  color: var(--rz-text-muted);
}
.st__choices {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 16px;
  margin: 16px 0 0;
}
.st__source {
  width: 160px;
}
.st__frameworks {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.st__guides {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  margin-left: auto;
}
.st__guide {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
.st__waiting {
  margin-bottom: 16px;
}
.st__steps {
  margin: 8px 0 32px;
}
/* What to do is beside the text, not under it. */
.st__steps :deep(.gt-stepper__step) {
  grid-template: auto auto 1fr / 24px minmax(0, 1fr) minmax(0, 1.3fr);
}
.st__steps :deep(.gt-stepper__label) {
  font-size: 15px;
}
.st__steps :deep(.gt-stepper__body) {
  display: contents;
}
.st__steps :deep(.gt-choice) {
  grid-column: 2;
  margin-top: 8px;
}
/* The mark is the design's lamp, green when the step is done. */
.st__steps :deep(.gt-stepper__dot) {
  width: 12px;
  height: 12px;
  margin: 6px;
  border: 1px solid color-mix(in srgb, var(--rz-text) 35%, transparent);
  background: var(--rz-surface);
}
.st__steps :deep(.gt-stepper__step--completed .gt-stepper__dot) {
  background: var(--rz-success);
}
.st__steps :deep(.gt-stepper__dot)::after {
  content: none;
}
.st__steps :deep(.gt-stepper__step)::after {
  left: 11px;
  width: 1px;
}
.st__do {
  display: flex;
  grid-area: 1 / 3 / -1;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  min-width: 0;
}
.st__code {
  align-self: stretch;
  max-height: 420px;
}
/* A prompt is prose: its lines are read, not lined up. */
.st__prompt :deep(.gt-code-block__code) {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.st__agent {
  margin-top: 8px;
}
.st__notice,
.st__prompt {
  margin-bottom: 16px;
}
.st__resources {
  margin: 16px 0 8px;
  font-size: 16px;
  font-weight: 600;
}
.st__tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 16px;
}
@media (max-width: 768px) {
  .st__steps :deep(.gt-stepper__step) {
    grid-template-columns: 24px minmax(0, 1fr);
  }
  .st__do {
    grid-area: auto / 2;
    margin-top: 12px;
  }
  .st__guides {
    margin-left: 0;
  }
}
</style>
