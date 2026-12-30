<script setup lang="ts">
// The settings of one field in three tabs (US-R216): General, Rules, Display.
// The first two settings of Rules are the same for every type; the rest are
// what the type needs. Every change goes to the component's draft, so another
// field can be opened without losing it.
import { GTAlert, GTButton, GTCheckbox, GTCheckboxGroup, GTCluster, GTIconButton, GTInput, GTModal, GTSelect, GTStack, GTTabPanel, GTTabs } from '@grundtone/vue'
import type { Field, FieldType } from '~/composables/useResonans'
import type { List } from '~/composables/useLists'
import { conditionChoices, groupChoices, titleState, type DraftField } from '~/utils/componentDraft'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { useTimeZone } from '~/composables/useTimeZone'
import ZoneNote from '~/components/editor/ZoneNote.vue'
import ChoiceSearch from '~/components/ChoiceSearch.vue'
import ChoiceRows from '~/components/model/ChoiceRows.vue'
import { defaultLabel, fieldLabel, type FieldTypeInfo, type ModelComponent } from '~/utils/components'
import { groupLabel, groupOf } from '~/utils/fieldLayout'
import { assetKinds, DEFAULT_LINK_KINDS, formats, linkKinds, typeLabels } from '~/utils/fieldOptions'
import { languageName } from '~/utils/media'
import { fromClock, toClock } from '~/utils/zonedTime'

const props = defineProps<{
  draft: DraftField[]
  field: DraftField
  /** The component as it is saved. */
  component: ModelComponent
  types: FieldTypeInfo[]
  components: ModelComponent[]
  lists: List[]
  /** The project requires alt text on every image. */
  projectAlt: boolean
  canEdit: boolean
  /** A change is on its way: the field cannot be deleted under it. */
  busy?: boolean
  /** What is wrong with a setting, by its name, after a refused save. */
  errors: Record<string, string>
  /** How many values documents hold in the field. */
  values: number
}>()
const emit = defineEmits<{
  change: [change: Partial<Field>]
  type: [type: FieldType]
  duplicate: []
  remove: []
}>()

const { t, locale } = useT()
const f = computed(() => props.field)
const labels = computed(() => typeLabels(t))
const uid = useId()
const tab = ref(`${uid}-general`)
const tabs = computed(() => [
  { id: `${uid}-general`, label: t('General') },
  { id: `${uid}-rules`, label: t('Rules') },
  { id: `${uid}-display`, label: t('Display') },
])

const info = computed(() => props.types.find((x) => x.type === f.value.type))
const change = (c: Partial<Field>) => emit('change', c)

// The choice that only opens a dialog (a new group) leaves the drop-down on it,
// though the field has not changed: it goes back until it has.
const root = ref<HTMLElement | null>(null)
async function settle(name: string, value: () => string) {
  await nextTick()
  const el = root.value?.querySelector<HTMLSelectElement>(`select[name="${name}"]`)
  if (el) el.value = value()
}
// Text boxes give strings: an empty one is no limit, anything else a number.
const text = (v: unknown) => (v === undefined || v === null ? '' : String(v))
function number(name: 'minLength' | 'maxLength' | 'min' | 'max' | 'minItems' | 'maxItems', v: string) {
  const n = Number(v)
  change({ [name]: v.trim() === '' || Number.isNaN(n) ? undefined : n })
}

// The types to choose: those offered for new fields, the field's own and the
// one it is saved with. Once it has values, those that would lose them all are
// a group of their own.
const saved = computed(() => props.component.fields.find((x) => x.name === f.value.was && !x.removed))
const typeOptions = computed(() => {
  const all = props.types
    .filter((x) => x.offered || x.type === f.value.type || x.type === saved.value?.type)
    .map((x) => ({ value: x.type, label: labels.value[x.type] ?? x.label }))
  const from = saved.value && props.types.find((x) => x.type === saved.value!.type)
  if (!from || !props.values) return all
  const follows = (type: FieldType) => type === from.type || from.convertsTo.includes(type)
  const groups = [
    { label: t('Values can follow'), options: all.filter((x) => follows(x.value)) },
    { label: props.values === 1 ? t('The 1 value would be lost') : t('All {n} values would be lost', { n: props.values }), options: all.filter((x) => !follows(x.value)) },
  ]
  return groups.filter((g) => g.options.length)
})
// Translated on loses nothing, so it is said here and not asked about.
const becomesTranslated = computed(() => !!props.values && !!f.value.i18n && !!saved.value && !saved.value.i18n && saved.value.type === f.value.type)
const translatedSays = computed(() => {
  const language = languageName(main.value, locale.value)
  return props.values === 1
    ? t('Nothing is lost: the 1 value becomes {language}, and other languages show the {language} text until they are translated.', { language })
    : t('Nothing is lost: the {n} values become {language}, and other languages show the {language} text until they are translated.', { n: props.values, language })
})

// --- rules --------------------------------------------------------------------
// The last box that is on cannot be turned off: a field that allows nothing
// could never be filled in.
function boxes(all: { value: string; label: string }[], on: string[]) {
  return all.map((o) => ({ ...o, disabled: on.length === 1 && on[0] === o.value }))
}
const kindsOn = computed(() => f.value.assetKinds ?? assetKinds(t).map((x) => x.value))
const formatsOn = computed(() => f.value.formatting ?? formats(t).map((x) => x.value))
// Studio cannot put a component in a text yet, so it is not offered to a field
// that does not have it.
const offered = computed(() => formats(t).filter((x) => x.value !== 'components' || formatsOn.value.includes(x.value)))
const linksOn = computed(() => f.value.linkKinds ?? DEFAULT_LINK_KINDS)

const nestable = computed(() => props.components.filter((c) => c.kind === 'nestable' || c.kind === 'universal').map((c) => ({ value: c.name, label: c.name })))
const allowHelp = computed(() => t('Editors only see these under "Add component"'))
const contentTypes = computed(() => props.components.filter((c) => c.kind === 'content_type').map((c) => ({ value: c.name, label: c.name })))

// An Option field takes its choices from a list, or has them typed here.
const TYPED = ':typed'
const source = computed(() => f.value.list ?? TYPED)
const sources = computed(() => [
  ...props.lists.map((l) => ({ value: l.name, label: t('The list "{name}"', { name: l.name }) })),
  { value: TYPED, label: t('Choices typed here') },
])
const setSource = (v: string) => change(v === TYPED ? { list: undefined, default: undefined } : { list: v, options: undefined, optionNames: undefined, default: undefined })
// Several choices are check boxes or a drop-down; one is radio buttons or one.
const displays = computed(() => [
  { value: 'dropdown', label: t('Dropdown') },
  f.value.multiple ? { value: 'checkboxes', label: t('Checkboxes') } : { value: 'radio', label: t('Radio buttons') },
])

const FURTHER: FieldType[] = ['string', 'text', 'richtext', 'number', 'date', 'asset', 'enum', 'link', 'reference', 'blocks', 'component', 'mediaEmbed']

// The default is one value; a translated field gets it in every language.
const { languages, main, load: loadLanguages } = useContentLanguages()
const { zone, range, load: loadZone } = useTimeZone()
onMounted(() => Promise.all([loadLanguages(), loadZone()]))
const WITH_DEFAULT: FieldType[] = ['string', 'text', 'richtext', 'number', 'boolean', 'date', 'enum']
const defaultText = computed(() => {
  const d = f.value.default
  if (d && typeof d === 'object' && !Array.isArray(d)) return text(Object.values(d)[0])
  return text(Array.isArray(d) ? d[0] : d)
})
const { choices, many, isGone, nameOf, find } = useChoices(() => f.value, locale, () => (f.value.list && defaultText.value ? [defaultText.value] : []))
/** What was typed as the field stores it; nothing typed is no default. */
function asDefault(v: string, f: Pick<Field, 'type' | 'i18n' | 'multiple'>): unknown {
  if (v.trim() === '') return undefined
  if (f.type === 'number') return Number.isNaN(Number(v)) ? undefined : Number(v)
  if (f.type === 'boolean') return v === 'true'
  if (f.type === 'enum' && f.multiple) return [v]
  return f.i18n ? Object.fromEntries(languages.value.map((l) => [l, v])) : v
}
const setDefault = (v: string) => change({ default: asDefault(v, f.value) })
// A default has the shape of the field, so it follows Translated and Several.
const setShape = (c: Partial<Field>) => change({ ...c, default: asDefault(defaultText.value, { ...f.value, ...c }) })
/** One file has no fewest and no most, so they go with Several files. */
const setSeveral = (on: boolean) => change({ multiple: on, ...(!on && { minItems: undefined, maxItems: undefined }) })
/** The default when it was deleted from the list. */
const goneDefault = computed(() => (f.value.type === 'enum' && f.value.list && defaultText.value && isGone(defaultText.value) ? defaultText.value : ''))
const goneSays = computed(() => (goneDefault.value ? t('{value} is no longer in the list, so new documents get no default. Choose another.', { value: goneDefault.value }) : ''))
const defaultOptions = computed(() => [
  { value: '', label: t('None') },
  ...(f.value.type === 'boolean'
    ? [
        { value: 'true', label: t('Yes') },
        { value: 'false', label: t('No') },
      ]
    : choices.value),
  ...(goneDefault.value ? [{ value: goneDefault.value, label: t('{value} (no longer a choice)', { value: goneDefault.value }) }] : []),
])

// --- display ------------------------------------------------------------------
const NEW_GROUP = ':new'
const groupOptions = computed(() => [...groupChoices(props.draft).map((g) => ({ value: g, label: groupLabel(t, g) })), { value: NEW_GROUP, label: t('New group…') }])
const group = reactive({ open: false, name: '', tried: false })
function setGroup(v: string) {
  if (v !== NEW_GROUP) return change({ group: v })
  Object.assign(group, { open: true, name: '', tried: false })
  void settle('group', () => groupOf(f.value))
}
function addGroup() {
  group.tried = true
  if (!group.name.trim()) return
  change({ group: group.name.trim() })
  group.open = false
}
const conditions = computed(() => [
  { value: '', label: t('Always') },
  ...conditionChoices(props.draft, f.value.key).map((x) => ({ value: x.key, label: t('{field} is filled in', { field: x.name }) })),
])
const title = computed(() => titleState(props.draft, f.value.key))
const titleHint = computed(() => {
  if (title.value.byDefault) return t('The first field is the title until another is chosen')
  return title.value.replaces ? t('Replaces {field} as the title', { field: title.value.replaces }) : ''
})
// After it is turned on, the note says which field it took over from.
const replaced = ref('')
watch(() => f.value.key, () => (replaced.value = ''))
function setTitle(on: boolean) {
  replaced.value = on ? title.value.replaces : ''
  change({ useAsTitle: on || undefined })
}

const lede = computed(() => (info.value ? (labels.value[f.value.type] ?? info.value.label) : f.value.type))
</script>

<template>
  <section ref="root" class="fs" :aria-label="t('Settings of {name}', { name: f.name })">
    <GTCluster as="header" align="center" gap="sm" class="fs__head">
      <h4 class="fs__name">{{ f.name }}</h4>
      <span class="fs__muted">{{ lede }}</span>
      <span class="fs__sp" />
      <template v-if="canEdit">
        <GTIconButton icon="copy" size="sm" :label="t('Duplicate')" @click="emit('duplicate')" />
        <GTIconButton icon="trash" size="sm" :label="t('Delete field')" :disabled="busy" @click="emit('remove')" />
      </template>
    </GTCluster>

    <GTTabs v-model="tab" :tabs="tabs" :aria-label="t('Settings of {name}', { name: f.name })">
      <GTTabPanel :id="tabs[0]!.id">
        <fieldset :disabled="!canEdit" class="fs__set">
          <GTStack gap="md">
            <div class="fs__pair">
              <GTInput
                :model-value="f.name"
                class="fs__mono"
                name="field-name"
                block
                :disabled="!canEdit"
                :label="t('Technical name')"
                :help-text="t('Used in the API. Changing it renames stored values')"
                :error-text="errors.name"
                @update:model-value="change({ name: $event })"
              />
              <GTInput
                :model-value="f.label ?? ''"
                name="field-label"
                block
                :disabled="!canEdit"
                :label="t('Label')"
                :placeholder="defaultLabel(f.name)"
                :help-text="t('Editors see: {label}', { label: fieldLabel(f) })"
                :error-text="errors.label"
                @update:model-value="change({ label: $event })"
              />
            </div>
            <GTSelect placeholder=""
              :model-value="f.type"
              :options="typeOptions"
              name="field-type"
              :disabled="!canEdit"
              :label="t('Type')"
              :help-text="t('Changing the type converts values where it can, and shows you first what is lost')"
              :error-text="errors.type"
              @update:model-value="emit('type', $event as FieldType)"
            />
            <GTInput
              :model-value="f.help ?? ''"
              name="field-help"
              block
              :disabled="!canEdit"
              :label="t('Help text')"
              :placeholder="t('Optional')"
              :help-text="t('Shown under the field in the editor')"
              :error-text="errors.help"
              @update:model-value="change({ help: $event })"
            />
            <GTCheckbox
              v-if="info?.translatable"
              :model-value="!!f.i18n"
              name="field-i18n"
              :disabled="!canEdit"
              :label="t('Translated')"
              :help-text="t('Each language gets its own value. Off: one value for all languages')"
              @update:model-value="setShape({ i18n: $event })"
            />
            <GTAlert v-if="becomesTranslated" variant="info">{{ translatedSays }}</GTAlert>
          </GTStack>
        </fieldset>
      </GTTabPanel>

      <GTTabPanel :id="tabs[1]!.id">
        <fieldset :disabled="!canEdit" class="fs__set">
          <GTStack gap="md">
            <GTCheckbox
              :model-value="!!f.required"
              name="field-required"
              :disabled="!canEdit"
              :label="t('Required')"
              :help-text="t('The document cannot be published while it is empty')"
              @update:model-value="change({ required: $event })"
            />
            <template v-if="WITH_DEFAULT.includes(f.type)">
              <div v-if="f.type === 'enum' && many" class="fs__native">
                <span :id="`${uid}-default-label`">{{ t('Default value') }}</span>
                <ChoiceSearch :picked="defaultText ? [defaultText] : []" :labelled-by="`${uid}-default-label`" :name-of="nameOf" :is-gone="isGone" :find="find" :disabled="!canEdit" @change="setDefault($event[0] ?? '')" />
                <p class="rz-field__hint" :class="{ fs__error: errors.default || goneSays }">{{ errors.default || goneSays || t('Filled in on new documents') }}</p>
              </div>
              <GTSelect placeholder=""
                v-else-if="f.type === 'boolean' || f.type === 'enum'"
                :model-value="defaultText"
                :options="defaultOptions"
                name="field-default"
                :disabled="!canEdit"
                :label="t('Default value')"
                :help-text="t('Filled in on new documents')"
                :error-text="errors.default || goneSays"
                @update:model-value="setDefault"
              />
              <div v-else-if="f.type === 'date'" class="fs__native">
                <label :for="`${uid}-default`">{{ t('Default value') }}</label>
                <input v-if="f.includeTime" :id="`${uid}-default`" key="time" class="rz-input" type="datetime-local" :value="toClock(defaultText, zone)" v-bind="range(f)" @input="setDefault(fromClock(($event.target as HTMLInputElement).value, zone))" />
                <input v-else :id="`${uid}-default`" key="day" class="rz-input" type="date" :value="defaultText" @input="setDefault(($event.target as HTMLInputElement).value)" />
                <ZoneNote v-if="f.includeTime" />
                <p v-if="errors.default" class="rz-field__hint fs__error">{{ errors.default }}</p>
                <p v-else class="rz-field__hint">{{ t('Filled in on new documents') }}</p>
              </div>
              <GTInput
                v-else
                :model-value="defaultText"
                name="field-default"
                block
                :type="f.type === 'number' ? 'number' : 'text'"
                :disabled="!canEdit"
                :label="t('Default value')"
                :placeholder="t('None')"
                :help-text="t('Filled in on new documents')"
                :error-text="errors.default"
                @update:model-value="setDefault"
              />
            </template>

            <template v-if="f.type === 'string' || f.type === 'text'">
              <div class="fs__pair">
                <GTInput :model-value="text(f.minLength)" name="min-length" type="number" block placeholder="0" :disabled="!canEdit" :label="t('Shortest')" :error-text="errors.minLength" @update:model-value="number('minLength', $event)" />
                <GTInput :model-value="text(f.maxLength)" name="max-length" type="number" block :placeholder="f.type === 'string' ? '80' : t('No limit')" :disabled="!canEdit" :label="t('Longest')" :help-text="t('Characters')" :error-text="errors.maxLength" @update:model-value="number('maxLength', $event)" />
              </div>
              <GTInput :model-value="f.pattern ?? ''" class="fs__mono" name="pattern" block :placeholder="t('Optional')" :disabled="!canEdit" :label="t('Pattern')" :help-text="t('A regular expression the value must match')" :error-text="errors.pattern" @update:model-value="change({ pattern: $event })" />
            </template>

            <GTCheckboxGroup v-else-if="f.type === 'richtext'" :model-value="formatsOn" name="formatting" :options="boxes(offered, formatsOn)" :disabled="!canEdit" :label="t('Allowed formatting')" :error-text="errors.formatting" @update:model-value="change({ formatting: $event })" />

            <template v-else-if="f.type === 'number'">
              <div class="fs__pair">
                <GTInput :model-value="text(f.min)" name="min" type="number" block :placeholder="t('No limit')" :disabled="!canEdit" :label="t('Smallest')" :error-text="errors.min" @update:model-value="number('min', $event)" />
                <GTInput :model-value="text(f.max)" name="max" type="number" block :placeholder="t('No limit')" :disabled="!canEdit" :label="t('Largest')" :error-text="errors.max" @update:model-value="number('max', $event)" />
              </div>
              <GTCheckbox :model-value="!!f.integer" name="integer" :disabled="!canEdit" :label="t('Whole numbers only')" @update:model-value="change({ integer: $event })" />
            </template>

            <template v-else-if="f.type === 'date'">
              <GTCheckbox :model-value="!!f.includeTime" name="include-time" :disabled="!canEdit" :label="t('Include time')" @update:model-value="change({ includeTime: $event, default: undefined })" />
              <div class="fs__pair">
                <div class="fs__native">
                  <label :for="`${uid}-earliest`">{{ t('Earliest') }}</label>
                  <input :id="`${uid}-earliest`" class="rz-input" type="date" :value="f.earliest ?? ''" @input="change({ earliest: ($event.target as HTMLInputElement).value })" />
                  <p v-if="errors.earliest" class="rz-field__hint fs__error">{{ errors.earliest }}</p>
                </div>
                <div class="fs__native">
                  <label :for="`${uid}-latest`">{{ t('Latest') }}</label>
                  <input :id="`${uid}-latest`" class="rz-input" type="date" :value="f.latest ?? ''" @input="change({ latest: ($event.target as HTMLInputElement).value })" />
                  <p v-if="errors.latest" class="rz-field__hint fs__error">{{ errors.latest }}</p>
                </div>
              </div>
            </template>

            <template v-else-if="f.type === 'asset'">
              <GTCheckboxGroup :model-value="kindsOn" name="asset-kinds" :options="boxes(assetKinds(t), kindsOn)" :disabled="!canEdit" :label="t('Allowed files')" :error-text="errors.assetKinds" @update:model-value="change({ assetKinds: $event })" />
              <GTCheckbox
                :model-value="projectAlt || !!f.requireAlt"
                name="require-alt"
                :disabled="!canEdit || projectAlt"
                :label="t('Require alt text')"
                :help-text="projectAlt ? t('Required by the project') : undefined"
                @update:model-value="change({ requireAlt: $event })"
              />
              <GTCheckbox :model-value="!!f.multiple" name="multiple" :disabled="!canEdit" :label="t('Several files')" :help-text="t('Turns the field into a gallery')" @update:model-value="setSeveral" />
            </template>

            <template v-else-if="f.type === 'enum'">
              <GTSelect placeholder="" :model-value="source" :options="sources" name="choices-from" :disabled="!canEdit" :label="t('Choices come from')" :help-text="t('Lists are shared between fields and edited under Lists')" :error-text="errors.list" @update:model-value="setSource" />
              <ChoiceRows v-if="!f.list" :field="f" :component="component" :languages="languages" :main="main" :can-edit="canEdit" :error-text="errors.options" @change="change" />
              <GTCheckbox :model-value="!!f.multiple" name="multiple" :disabled="!canEdit" :label="t('Allow several choices')" @update:model-value="setShape({ multiple: $event, display: undefined })" />
              <GTSelect placeholder="" :model-value="f.display ?? 'dropdown'" :options="displays" name="display" :disabled="!canEdit" :label="t('Show as')" :error-text="errors.display" @update:model-value="change({ display: $event as Field['display'] })" />
            </template>

            <template v-else-if="f.type === 'link'">
              <GTCheckboxGroup :model-value="linksOn" name="link-kinds" :options="boxes(linkKinds(t), linksOn)" :disabled="!canEdit" :label="t('Can link to')" :error-text="errors.linkKinds" @update:model-value="change({ linkKinds: $event })" />
              <GTCheckbox :model-value="!!f.newTab" name="new-tab" :disabled="!canEdit" :label="t('Allow opening in a new tab')" @update:model-value="change({ newTab: $event })" />
            </template>

            <GTCheckboxGroup v-else-if="f.type === 'reference'" :model-value="f.refs ?? (f.ref ? [f.ref] : [])" name="refs" :options="contentTypes" :disabled="!canEdit" :label="t('Content types')" :error-text="errors.refs" @update:model-value="change({ refs: $event, ref: undefined })" />

            <GTCheckboxGroup v-else-if="f.type === 'blocks'" :model-value="f.allow ?? []" name="allow" :options="nestable" :disabled="!canEdit" :label="t('Allowed components')" :help-text="allowHelp" :error-text="errors.allow" @update:model-value="change({ allow: $event })" />

            <GTSelect :placeholder="t('Choose a component')" v-else-if="f.type === 'component'" :model-value="f.component ?? ''" :options="nestable" name="component" :disabled="!canEdit" :label="t('Component')" :help-text="t('Always exactly one, filled in on every document')" :error-text="errors.component" @update:model-value="change({ component: $event })" />

            <GTInput v-else-if="f.type === 'mediaEmbed'" :model-value="(f.sites ?? []).join(', ')" class="fs__mono" name="sites" block :placeholder="t('Any')" :disabled="!canEdit" :label="t('Allowed sites')" :help-text="t('Comma-separated')" :error-text="errors.sites" @change="change({ sites: ($event.target as HTMLInputElement).value.split(',').map((x) => x.trim()).filter(Boolean) })" />

            <div v-if="f.type === 'blocks' || (f.type === 'asset' && f.multiple)" class="fs__pair">
              <GTInput :model-value="text(f.minItems)" name="min-items" type="number" block placeholder="0" :disabled="!canEdit" :label="t('Fewest')" :error-text="errors.minItems" @update:model-value="number('minItems', $event)" />
              <GTInput :model-value="text(f.maxItems)" name="max-items" type="number" block :placeholder="t('No limit')" :disabled="!canEdit" :label="t('Most')" :error-text="errors.maxItems" @update:model-value="number('maxItems', $event)" />
            </div>

            <p v-if="!FURTHER.includes(f.type)" class="fs__muted fs__none">{{ t('This type has no further rules') }}</p>
          </GTStack>
        </fieldset>
      </GTTabPanel>

      <GTTabPanel :id="tabs[2]!.id">
        <fieldset :disabled="!canEdit" class="fs__set">
          <GTStack gap="md">
            <GTSelect placeholder="" :model-value="groupOf(f)" :options="groupOptions" name="group" :disabled="!canEdit" :label="t('Group in the editor')" :help-text="t('Groups become tabs in the editor')" :error-text="errors.group" @update:model-value="setGroup" />
            <GTSelect placeholder="" :model-value="f.width ?? 'full'" :options="[{ value: 'full', label: t('Full') }, { value: 'half', label: t('Half') }]" name="width" :disabled="!canEdit" :label="t('Width')" :error-text="errors.width" @update:model-value="change({ width: $event as Field['width'] })" />
            <GTCheckbox
              v-if="title.can"
              :model-value="title.on"
              name="use-as-title"
              :disabled="!canEdit || title.byDefault"
              :label="t('Use as the title in lists and layers')"
              :help-text="replaced ? t('Replaces {field} as the title', { field: replaced }) : titleHint"
              @update:model-value="setTitle"
            />
            <GTSelect placeholder="" :model-value="f.showWhen ?? ''" :options="conditions" name="show-when" :disabled="!canEdit" :label="t('Show only when')" :error-text="errors.showWhen" @update:model-value="change({ showWhen: $event || undefined })" />
          </GTStack>
        </fieldset>
      </GTTabPanel>
    </GTTabs>

    <GTModal v-model:open="group.open" :title="t('New group')">
      <GTStack as="form" @submit.prevent="addGroup">
        <GTInput v-model="group.name" name="group-name" :label="t('Name')" block required :maxlength="40" :help-text="t('The group is there as long as a field uses it')" :error-text="group.tried && !group.name.trim() ? t('Enter a name.') : ''" />
      </GTStack>
      <template #footer>
        <GTButton variant="outlined" @click="group.open = false">{{ t('Cancel') }}</GTButton>
        <GTButton variant="primary" @click="addGroup">{{ t('Add') }}</GTButton>
      </template>
    </GTModal>
  </section>
</template>

<style scoped>
.fs__head {
  margin: 0 0 var(--space-sm, 8px);
}
.fs__name {
  margin: 0;
  font-family: var(--rz-font-mono);
  font-size: 1em;
  font-weight: 500;
}
.fs__sp {
  flex: 1;
}
.fs__muted {
  color: var(--rz-text-muted);
}
.fs__none {
  margin: 0;
}
.fs__set {
  margin: 0;
  padding: var(--space-sm, 8px) 0 0;
  border: 0;
  min-width: 0;
}
.fs__pair {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: 12px;
  align-items: start;
}
.fs__mono :deep(input) {
  font-family: var(--rz-font-mono);
}
.fs__native > span,
.fs__native label {
  display: block;
  margin-bottom: 5px;
  font-weight: 500;
}
.fs__native p {
  margin: 4px 0 0;
}
.fs__error {
  color: var(--rz-danger);
}
</style>
