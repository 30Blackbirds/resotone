<script setup lang="ts">
// Project (US-R310): its name and id, how its documents are made, the page it
// opens on and its time zone (US-R041), whether pages must be approved
// (US-R166), and which content types it uses. The home page is kept by its id,
// so a new address does not lose it. In the bin it counts as not chosen, and
// counts again once it is restored.
import { GTAlert, GTButton, GTCheckbox, GTCluster, GTIcon, GTInput, GTSelect, GTToggle } from '@grundtone/vue'
import TimeZoneField from '~/components/project/TimeZoneField.vue'
import SettingsPage from '~/components/settings/SettingsPage.vue'
import type { HomePage } from '~/composables/useResonans'
import { useTimeZone } from '~/composables/useTimeZone'
import { useCopy } from '~/composables/useCopy'
import type { TreeItem } from '~/utils/editor/types'
import { cloneJson } from '~/utils/cloneJson'
import { errorText } from '~/utils/errorText'
import { tabLabel } from '~/utils/names'
import { fieldRefusal } from '~/utils/projects'
import { yesNo } from '~/utils/settingsPages'
import { errorStatus } from '~/utils/shell'
import { atLeast } from '~/utils/workspace'
import { cityOf, fromClock, ownZone, toClock } from '~/utils/zonedTime'

const { t } = useT()
const auth = useAuth()
const ws = useWorkspace()
const api = useResonans()
const orgs = useOrganisations()
const copy = useCopy()
const id = computed(() => ws.project.value?.id ?? '')
/** The name and the approval are the Admin's; dev mode has no name to change. */
const isAdmin = computed(() => atLeast(ws.role.value, 'admin'))
const canName = computed(() => isAdmin.value && auth.enabled.value)

const blank = () => ({ name: ws.project.value?.name ?? '', types: [] as string[], defaultType: '', specialSlugs: false, home: '', timeZone: '', approval: false })
type Form = ReturnType<typeof blank>
const form = reactive<Form>(blank())
/** The same as the server has it. */
const saved = ref<Form>(blank())
const changed = (...of: (keyof Form)[]) => of.some((k) => JSON.stringify(form[k]) !== JSON.stringify(saved.value[k]))
const dirty = computed(() => ready.value && changed(...(Object.keys(saved.value) as (keyof Form)[])))
/** Puts what the server answered in the form too. */
function store(part: Partial<Form>) {
  Object.assign(form, part)
  saved.value = { ...saved.value, ...cloneJson(part) }
}

const ready = ref(false)
const failed = ref('')
const errors = reactive({ name: '', home: '', timeZone: '' })
/** Every content type, and those a document of its own can be made of. */
const types = shallowRef<string[]>([])
const documentTypes = shallowRef<string[]>([])
const pages = shallowRef<TreeItem[]>([])
const home = ref<HomePage | null>(null)
let version = 0
// The editor under this window shows times on the same clock.
const { setting: zone } = useTimeZone()

onMounted(async () => {
  try {
    const [project, profile, schema, documents, page, timeZone, approval, tree] = await Promise.all([
      canName.value ? orgs.project(id.value) : null,
      api.getSettings(), api.schema(), api.documentSettings(), api.homePage(), api.timeZone(), api.approvalRequired(),
      api.editor.tree().catch(() => []),
    ])
    version = project?.version ?? 0
    types.value = profile.allTypes
    documentTypes.value = schema.docTypes.filter((d) => !d.singleton).map((d) => d.type)
    pages.value = tree
    home.value = page
    zone.value = timeZone
    store({
      ...(project && { name: project.name }),
      types: profile.enabledTypes?.length ? profile.enabledTypes : profile.allTypes,
      ...documents, home: page.documentId ?? '', timeZone, approval,
    })
    ready.value = true
  } catch (e) {
    failed.value = errorText(t, e)
  }
})

const typeOptions = computed(() => [
  { value: '', label: t('None: it is chosen each time') },
  // A type that was off is not in the schema until it is saved as on.
  ...types.value.filter((x) => form.types.includes(x) && (documentTypes.value.includes(x) || !saved.value.types.includes(x))).map((x) => ({ value: x, label: tabLabel(x) })),
])
function use(type: string, on: boolean) {
  form.types = types.value.filter((x) => (x === type ? on : form.types.includes(x)))
  if (!form.types.includes(form.defaultType)) form.defaultType = ''
}

/** The chosen page cannot be opened now: it is in the bin, or gone for good. */
const missing = computed(() => !!home.value?.documentId && home.value.source !== 'setting')
const pageOptions = computed(() => {
  const list = pages.value.map((p) => ({ value: p.id, label: p.title || p.slug }))
  if (form.home && !list.some((o) => o.value === form.home)) {
    list.unshift({ value: form.home, label: home.value?.document?.id === form.home ? home.value.document.title : t('A page that is not available') })
  }
  return [{ value: '', label: t('The page with the address "home"') }, ...list]
})

const labelled = (options: { value: string; label: string }[], value: string) => options.find((o) => o.value === value)?.label ?? value
const values = computed(() =>
  ready.value
    ? [
        { label: t('Project name'), value: form.name },
        { label: t('Project id'), value: id.value },
        { label: t('Default content type'), value: labelled(typeOptions.value, form.defaultType) },
        { label: t('Allow special characters in slugs'), value: yesNo(t, form.specialSlugs) },
        { label: t('Home page'), value: labelled(pageOptions.value, form.home) },
        { label: t('Time zone'), value: form.timeZone || t('None: each person sees their own') },
        { label: t('Pages must be approved before they are published'), value: yesNo(t, form.approval) },
        { label: t('Content types in use'), value: form.types.map(tabLabel).join(', ') },
      ]
    : [],
)

/** What another time zone does, before it is saved. */
const moves = computed(() => {
  if (!changed('timeZone')) return null
  const [from, to] = [saved.value.timeZone || ownZone(), form.timeZone || ownZone()]
  const [day, evening] = [toClock(new Date().toISOString(), from).slice(0, 10), '19:30']
  const there = toClock(fromClock(`${day}T${evening}`, from), to).slice(11)
  const says = [t(', and the site gets the same times as before.')]
  if (!form.timeZone) says.push(t('Each person sees them in their own time zone.'))
  if (there !== evening) says.push(t('Studio shows them on another clock: what is {time} in {from} is shown as {there} in {to}.', { time: evening, from: cityOf(from), there, to: cityOf(to) }))
  says.push(t('Pages that are planned go live at the same moment.'))
  return says.join(' ')
})

// Each part is a call of its own. What is saved stays saved when a later one
// is refused.
async function save() {
  Object.assign(errors, { name: '', home: '', timeZone: '' })
  if (!form.name.trim()) errors.name = t('Name is required')
  if (errors.name) return false
  try {
    const refused = changed('name') && (await rename())
    if (refused) return refused
    if (changed('types')) {
      // All of them is stored as none, so that a new type is on by itself.
      await api.putSettings(form.types.length === types.value.length ? [] : form.types)
      store({ types: form.types })
      await refreshNuxtData('schema')
    }
    if (changed('defaultType', 'specialSlugs')) store(await api.setDocumentSettings({ defaultType: form.defaultType, specialSlugs: form.specialSlugs }))
    if (changed('home')) {
      home.value = await api.setHomePage(form.home || null)
      store({ home: home.value.documentId ?? '' })
    }
    if (changed('timeZone')) {
      zone.value = await api.setTimeZone(form.timeZone)
      store({ timeZone: zone.value })
    }
    if (changed('approval')) {
      store({ approval: await api.setApprovalRequired(form.approval) })
      track('project.approval_required_set', { on: form.approval ? 'on' : 'off' })
    }
  } catch (e) {
    const why = fieldRefusal(t, e)
    if (why?.field !== 'home' && why?.field !== 'timeZone') throw e
    errors[why.field] = why.text
  }
  return !errors.home && !errors.timeZone
}
/** Why the name was not changed, when somebody else changed the project. */
async function rename(): Promise<string | undefined> {
  try {
    const p = await orgs.renameProject({ id: id.value, version }, form.name.trim())
    version = p.version
    store({ name: p.name })
    // The menu bar and the list of projects show it.
    await ws.loadMe()
  } catch (e) {
    if (errorStatus(e) === 412) return t('Someone else changed the settings, reload')
    throw e
  }
}
</script>

<template>
  <SettingsPage page="project" :title="t('Project')" :values="values" :dirty="dirty" :problem="failed" :save="save">
    <GTInput v-model="form.name" name="project-name" :label="t('Project name')" block required autocomplete="off" :disabled="!canName || !ready" :help-text="!isAdmin ? t('Only an Admin can change this.') : undefined" :error-text="errors.name" />
    <GTCluster align="end" gap="sm" class="pp__id">
      <GTInput :model-value="id" name="project-id" :label="t('Project id')" block readonly />
      <GTButton variant="outlined" @click="copy(id)"><GTIcon name="copy" size="sm" aria-hidden="true" />{{ t('Copy') }}</GTButton>
    </GTCluster>
    <GTSelect v-model="form.defaultType" placeholder="" name="default-type" :label="t('Default content type')" :help-text="t('Used when someone creates a document without choosing a type')" :options="typeOptions" :disabled="!ready" />
    <GTCheckbox v-model="form.specialSlugs" name="special-slugs" :label="t('Allow special characters in slugs')" :help-text="t('Off: only a–z, 0–9, dash and underscore, so URLs need no encoding')" :disabled="!ready" />

    <h3 class="pp__h">{{ t('The site') }}</h3>
    <GTSelect v-model="form.home" placeholder="" name="home-page" :label="t('Home page')" :help-text="t('The project opens on this page in the editor.')" :error-text="errors.home" :options="pageOptions" :disabled="!ready" />
    <GTAlert v-if="missing" variant="warning">
      {{ home?.document
        ? t('The page you chose is in the bin or deleted, so the project opens on "{title}". Restore the page, or choose another.', { title: home.document.title })
        : t('The page you chose is in the bin or deleted, so the project opens on the list of content. Restore the page, or choose another.') }}
    </GTAlert>
    <TimeZoneField v-model="form.timeZone" :error-text="errors.timeZone" :disabled="!ready" />
    <GTAlert v-if="moves" variant="info"><b>{{ t('No stored time is changed') }}</b>{{ moves }}</GTAlert>

    <h3 class="pp__h">{{ t('Review') }}</h3>
    <GTToggle
      v-model="form.approval"
      name="approval-required"
      :label="t('Pages must be approved before they are published')"
      :help-text="`${t('Off: review is a help, and a Publisher can always publish. On: Publish is switched off until someone other than the last person who changed the page has approved it.')} ${t('Global settings are not pages, and are published without approval.')}`"
      :disabled="!isAdmin || !ready"
    />
    <p v-if="!isAdmin" class="rz-field__hint pp__hint">{{ t('Only an Admin can change this.') }}</p>

    <fieldset class="pp__types">
      <legend><h3 class="pp__h">{{ t('Content types in use') }}</h3></legend>
      <p class="rz-field__hint pp__hint">{{ t('A type that is off is not in the menus, and no document can be made of it. Documents that exist are kept.') }}</p>
      <GTCheckbox v-for="x in types" :key="x" :model-value="form.types.includes(x)" :name="`type-${x}`" :label="tabLabel(x)" :disabled="!ready" @update:model-value="(on: boolean) => use(x, on)" />
    </fieldset>
  </SettingsPage>
</template>

<style scoped>
.pp__id > :first-child {
  flex: 1 1 240px;
}
.pp__id :deep(input) {
  font-family: var(--rz-font-mono);
  font-size: 13px;
}
.pp__h {
  margin: 16px 0 0;
  padding: 0;
  font-size: 16px;
  font-weight: 600;
}
.pp__types > legend {
  padding: 0;
}
.pp__types {
  display: grid;
  gap: 8px;
  margin: 0;
  padding: 0;
  border: 0;
}
.pp__hint {
  margin: 0;
}
</style>
