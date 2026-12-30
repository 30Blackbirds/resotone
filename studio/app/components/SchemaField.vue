<script setup lang="ts">
import { GTIconButton, GTRadioGroup } from '@grundtone/vue'
import AssetGallery from '~/components/editor/AssetGallery.vue'
import AssetPicker from '~/components/editor/AssetPicker.vue'
import ComponentList from '~/components/editor/ComponentList.vue'
import LinkField from '~/components/editor/LinkField.vue'
import OptionField from '~/components/editor/OptionField.vue'
import ReferenceField from '~/components/editor/ReferenceField.vue'
import ZoneNote from '~/components/editor/ZoneNote.vue'
import TextCount from '~/components/editor/TextCount.vue'
import { fieldLabel, MARK_EMPTY } from '~/utils/components'
import { COMPONENT_EDITOR } from '~/composables/useComponentEditor'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { useTimeZone } from '~/composables/useTimeZone'
import { fieldsOf, holdsComponents } from '~/utils/editor/componentTree'
import { filledIn, SELECTED_PATH } from '~/utils/fieldLayout'
import { FIELD_PROBLEMS, rulesBroken } from '~/utils/fieldProblems'
import { fieldKinds, languageName } from '~/utils/media'
import { fromClock, toClock } from '~/utils/zonedTime'
import type { BlockType, Field } from '~/composables/useResonans'

// The editor is most of its own weight, so it is fetched with the first text shown.
const RichTextField = defineAsyncComponent({
  loader: () => import('~/components/RichTextField.vue'),
  loadingComponent: () => h('div', { class: 'rz-textarea', 'data-loading': '' }),
  delay: 0,
})

// SchemaField renders ONE schema field into an input, driven entirely by the
// field definition (type + i18n). This is the core of the schema-driven editor:
// no content type is hardcoded. Scalars + i18n render as inputs; `richtext` uses
// the rich-text editor; a field that holds components lists them, and each is
// edited on its own (ComponentPanel). `array` still falls back to a validated
// JSON editor (next increment). blockDefs are the project's components.
// `path` is the field's location in the document body ("seoTitle",
// "body.2.heading"). Visual editing uses it to jump from a click in the preview
// to this field; it is optional so the field still works outside the editor.
// A translated field shows the language being edited (US-R120).
const { t, locale: speaks } = useT()
const props = defineProps<{ field: Field; modelValue: unknown; blockDefs?: BlockType[]; path?: string; /** Shown instead of the field's own label. */ heading?: string }>()
const emit = defineEmits<{ 'update:modelValue': [unknown] }>()

// The field's label as editors see it; every input of the field is named by it.
const fieldName = computed(() => fieldLabel(props.field))
const labelId = useId()
const { language, languages, main } = useContentLanguages()
const { zone, range } = useTimeZone()

// The field is empty and blocks publishing (US-R132).
const markEmpty = inject(MARK_EMPTY, null)
const missing = computed(() => {
  if (!markEmpty?.value || filledIn(props.field, props.modelValue, main.value)) return false
  // Publishing takes a missing single component as one with nothing filled in,
  // so it is the required fields inside it that are empty (US-R233).
  return props.field.type === 'component'
    ? fieldsOf(props.field.component ?? '', props.blockDefs ?? []).some((f) => f.required)
    : !!props.field.required
})

const missingText = computed(() =>
  props.field.i18n && languages.value.length > 1
    ? t('{field} is required in {language}. The document cannot be published while it is empty.', { field: fieldName.value, language: languageName(main.value, speaks.value) })
    : t('{field} is required. The document cannot be published while it is empty.', { field: fieldName.value }),
)

// The rules the value breaks, as the API says them (US-R113). They block
// publishing, never saving.
const allProblems = inject(FIELD_PROBLEMS, null)
const broken = computed(() => (allProblems?.value.length && props.path ? rulesBroken(t, allProblems.value, props.field, props.path, fieldName.value, language.value) : []))
const brokenId = useId()
/** Ties the text to what it is about: the box typed in, else the whole field. */
const ONE_BOX: Field['type'][] = ['string', 'text', 'richtext', 'number', 'date', 'datetime', 'url', 'mediaEmbed']
const countId = useId()
const zoneId = useId()
const hasTime = computed(() => props.field.type === 'datetime' || (props.field.type === 'date' && !!props.field.includeTime))
/** The longest a text may be, when the field has a limit: then it is counted. */
const longest = computed(() => (['string', 'text'].includes(props.field.type) ? props.field.maxLength : undefined))
const said = computed(() => ({
  'aria-required': props.field.required ? ('true' as const) : undefined,
  'aria-describedby': [longest.value !== undefined && countId, hasTime.value && zoneId, broken.value.length && brokenId].filter(Boolean).join(' ') || undefined,
  'aria-invalid': broken.value.length ? ('true' as const) : undefined,
}))
const around = computed(() => (broken.value.length && !ONE_BOX.includes(props.field.type) ? { 'aria-describedby': brokenId, role: 'group', 'aria-labelledby': labelId } : {}))

const holds = computed(() => holdsComponents(props.field))
// A Viewer reads: every control in the field is off (US-R113). A list of
// components is not one, since its rows only select.
const canEdit = inject(COMPONENT_EDITOR, null)?.canEdit
const locked = computed(() => canEdit?.value === false && !holds.value)

const selected = inject(SELECTED_PATH, null)

const isI18nScalar = computed(() => !!props.field.i18n && ['string', 'text'].includes(props.field.type))

function set(v: unknown) {
  emit('update:modelValue', v)
}

// A translated value is an object by language. Only the language on screen is
// written: the others stay, also one the project no longer has.
const texts = computed(() => {
  const v = props.modelValue
  return v && typeof v === 'object' && !Array.isArray(v) ? (v as Record<string, unknown>) : {}
})
const i18nText = computed(() => String(texts.value[language.value] ?? ''))
// A text that is emptied is no value, so it does not stand in the way of
// another type for the field later (US-R219).
function setI18n(v: unknown) {
  const o = { ...texts.value }
  if (v) o[language.value] = v
  else delete o[language.value]
  set(Object.keys(o).length ? o : undefined)
}

// `array` of strings (`items: string`): chips + add box, or a multi-select when
// the field declares `options`. Object arrays (non-block) still use a JSON editor.
const isStringList = computed(() => props.field.type === 'array' && props.field.items === 'string')
const list = computed<string[]>(() => (Array.isArray(props.modelValue) ? (props.modelValue as string[]) : []))
const newItem = ref('')
function addItem() {
  const v = newItem.value.trim()
  if (!v) return
  set([...list.value, v])
  newItem.value = ''
}
function removeItem(i: number) {
  set(list.value.filter((_, j) => j !== i))
}
function toggleOption(o: string, on: boolean) {
  const rest = list.value.filter((x) => x !== o)
  // keep the declared option order so saves are stable
  set((props.field.options ?? []).filter((x) => (x === o ? on : rest.includes(x))))
}

const jsonText = ref('')
watchEffect(() => {
  if (props.field.type === 'array' && !isStringList.value) {
    jsonText.value = JSON.stringify(props.modelValue ?? [], null, 2)
  }
})
const jsonError = ref('')
function commitJson() {
  try {
    set(JSON.parse(jsonText.value || '[]'))
    jsonError.value = ''
  } catch {
    jsonError.value = t('This is not valid JSON')
  }
}

const scalar = computed(() => String(props.modelValue ?? ''))

// A Yes or no field that has to be answered is two choices, and neither is made
// before somebody makes it (US-R226). A box that is not ticked would say No.
const answers = computed(() => [{ value: 'true', label: t('Yes') }, { value: 'false', label: t('No') }])
const answer = computed(() => (typeof props.modelValue === 'boolean' ? String(props.modelValue) : undefined))

// The arrows of a number stay within its rules. What is typed is taken as it is:
// the rules are the API's, and never stop a draft. Whole numbers are counted
// from the smallest, so that has to be whole too.
const numberLimits = computed(() => {
  const { min, max, integer } = props.field
  return { min: integer && min !== undefined ? Math.ceil(min) : min, max, step: integer ? 1 : 'any' }
})

// mediaEmbed: the editor pastes a URL (or an embed snippet); the server
// recognises the provider, normalises and stores {provider,id,url,options}.
// The hint below is a client-side guess from the host; the server decides.
const EMBED_HOSTS: Record<string, string> = {
  'bandcamp.com': 'Bandcamp',
  'www.youtube.com': 'YouTube', 'youtube.com': 'YouTube', 'm.youtube.com': 'YouTube',
  'music.youtube.com': 'YouTube', 'youtu.be': 'YouTube', 'www.youtube-nocookie.com': 'YouTube',
  'vimeo.com': 'Vimeo', 'www.vimeo.com': 'Vimeo', 'player.vimeo.com': 'Vimeo',
  'soundcloud.com': 'SoundCloud', 'www.soundcloud.com': 'SoundCloud', 'm.soundcloud.com': 'SoundCloud',
  'tidal.com': 'Tidal', 'www.tidal.com': 'Tidal', 'listen.tidal.com': 'Tidal', 'embed.tidal.com': 'Tidal',
  'open.qobuz.com': 'Qobuz', 'play.qobuz.com': 'Qobuz', 'widget.qobuz.com': 'Qobuz', 'www.qobuz.com': 'Qobuz',
}
const embedText = computed(() => {
  const v = props.modelValue as { url?: string } | string | undefined
  if (typeof v === 'string') return v
  return v?.url ?? ''
})
const embedProvider = computed(() => {
  let text = embedText.value.trim()
  if (!text) return ''
  if (text.startsWith('<')) {
    // An embed snippet: only its src is used, and only to read the host.
    text = /\ssrc\s*=\s*["']([^"']+)["']/i.exec(text)?.[1] ?? ''
  }
  try {
    const u = new URL(text)
    return u.protocol === 'https:' ? (EMBED_HOSTS[u.hostname.toLowerCase()] ?? '') : ''
  } catch {
    return ''
  }
})

// url: client-side hint only; the server is the authority (schemes + hosts).
const urlInvalid = computed(() => {
  if (!scalar.value) return false
  try {
    const u = new URL(scalar.value)
    const schemes = props.field.schemes?.length ? props.field.schemes : ['http', 'https']
    return !schemes.includes(u.protocol.replace(':', ''))
  } catch {
    return true
  }
})
</script>

<template>
  <component
    :is="locked ? 'fieldset' : 'div'"
    class="rz-field"
    :class="{ 'rz-field--on': path && selected === path }"
    :disabled="locked || undefined"
    :data-field-path="path"
    v-bind="around"
  >
    <label :id="labelId" class="rz-field__label">
      {{ heading ?? fieldName }}<span v-if="field.required" class="gt-input-label__required" aria-hidden="true" /> <span class="rz-chip" v-if="field.i18n">{{ languages.length > 1 ? language : 'i18n' }}</span>
      <span class="rz-chip">{{ field.type }}</span>
    </label>

    <!-- a translated text: the language being edited -->
    <template v-if="isI18nScalar">
      <textarea
        v-if="field.type !== 'string'"
        v-bind="said"
        :aria-label="`${fieldName} (${language})`"
        class="rz-textarea"
        :lang="language"
        :value="i18nText"
        @input="setI18n(($event.target as HTMLTextAreaElement).value)"
      />
      <input
        v-else
        v-bind="said"
        :aria-label="`${fieldName} (${language})`"
        class="rz-input"
        :lang="language"
        :value="i18nText"
        @input="setI18n(($event.target as HTMLInputElement).value)"
      />
    </template>
    <!-- Each language has an editor of its own: what is typed in one is never
         written to the other when the language is switched. -->
    <RichTextField
      v-else-if="field.type === 'richtext'"
      :key="field.i18n ? language : ''"
      v-bind="said"
      :aria-labelledby="labelId"
      :model-value="field.i18n ? texts[language] : modelValue"
      :formatting="field.formatting"
      :readonly="locked"
      @update:model-value="(v: unknown[] | undefined) => (field.i18n ? setI18n(v) : set(v))"
    />

    <!-- non-i18n scalars -->
    <input :aria-labelledby="labelId"
      v-else-if="field.type === 'string'"
      v-bind="said"
      class="rz-input"
      :type="field.format === 'email' ? 'email' : 'text'"
      :value="scalar"
      @input="set(($event.target as HTMLInputElement).value || undefined)"
    />
    <textarea :aria-labelledby="labelId"
      v-else-if="field.type === 'text'"
      v-bind="said"
      class="rz-textarea"
      :value="scalar"
      @input="set(($event.target as HTMLTextAreaElement).value || undefined)"
    />
    <input :aria-labelledby="labelId"
      v-else-if="field.type === 'number'"
      v-bind="{ ...said, ...numberLimits }"
      class="rz-input"
      type="number"
      :value="scalar"
      @input="set(($event.target as HTMLInputElement).value === '' ? undefined : Number(($event.target as HTMLInputElement).value))"
    />
    <input :aria-labelledby="labelId"
      v-else-if="field.type === 'date' && !hasTime"
      v-bind="said"
      :min="field.earliest"
      :max="field.latest"
      class="rz-input"
      type="date"
      :value="scalar"
      @input="set(($event.target as HTMLInputElement).value || undefined)"
    />
    <template v-else-if="hasTime">
      <input :aria-labelledby="labelId"
        v-bind="{ ...said, ...range(field) }"
        class="rz-input"
        type="datetime-local"
        :value="toClock(scalar, zone)"
        @input="set(fromClock(($event.target as HTMLInputElement).value, zone) || undefined)"
      />
      <ZoneNote :id="zoneId" />
    </template>
    <template v-else-if="field.type === 'url'">
      <input :aria-labelledby="labelId"
        v-bind="said"
        class="rz-input"
        type="url"
        placeholder="https://"
        :value="scalar"
        @input="set(($event.target as HTMLInputElement).value || undefined)"
      />
      <p v-if="urlInvalid" class="rz-field__hint" style="color: var(--rz-danger)">
        {{ t('Not an allowed URL for this field') }}
      </p>
    </template>
    <template v-else-if="field.type === 'mediaEmbed'">
      <input :aria-labelledby="labelId"
        v-bind="said"
        class="rz-input"
        :placeholder="t('Paste a link or embed code')"
        :value="embedText"
        @input="set(($event.target as HTMLInputElement).value || undefined)"
      />
      <p v-if="embedProvider" class="rz-field__hint">
        <span class="rz-chip">{{ embedProvider }}</span>
      </p>
      <p v-else-if="embedText" class="rz-field__hint" style="color: var(--rz-danger)">
        {{ t('Not a recognised media link. Supported: Bandcamp, YouTube, Vimeo, SoundCloud, Tidal, Qobuz.') }}
      </p>
      <p class="rz-field__hint">{{ t('For Bandcamp, paste the embed code from Share / Embed.') }}</p>
    </template>
    <OptionField v-else-if="field.type === 'enum'" :field="field" :labelled-by="labelId" :model-value="modelValue" @update:model-value="set" />
    <LinkField v-else-if="field.type === 'link'" :field="field" :name="fieldName" :model-value="modelValue" :readonly="locked" @update:model-value="set" />
    <GTRadioGroup v-else-if="field.type === 'boolean' && field.required" :aria-labelledby="labelId" :options="answers" required :model-value="answer" @update:model-value="set($event === 'true')" />
    <label v-else-if="field.type === 'boolean'" style="display: flex; gap: 8px; align-items: center">
      <input
        type="checkbox"
        :checked="!!modelValue"
        @change="set(($event.target as HTMLInputElement).checked)"
      />
      <span>{{ fieldName }}</span>
    </label>
    <AssetGallery
      v-else-if="field.type === 'asset' && field.multiple"
      :name="fieldName"
      :model-value="modelValue"
      :require-alt="field.requireAlt"
      :kinds="fieldKinds(field.assetKinds)"
      :fewest="field.minItems"
      :most="field.maxItems"
      @update:model-value="set"
    />
    <AssetPicker v-else-if="field.type === 'asset'" :model-value="modelValue" :require-alt="field.requireAlt" :kinds="fieldKinds(field.assetKinds)" @update:model-value="set" />
    <ReferenceField v-else-if="field.type === 'reference'" :field="field" :name="fieldName" :model-value="modelValue" :readonly="locked" @update:model-value="set" />

    <!-- components: a list to choose from, or the one there is -->
    <ComponentList v-else-if="holds" :field="field" :path="path ?? field.name" :labelled-by="labelId" />

    <!-- array of strings: multi-select when options are declared, else chips -->
    <template v-else-if="isStringList && field.options?.length">
      <label v-for="o in field.options" :key="o" style="display: flex; gap: 8px; align-items: center">
        <input type="checkbox" :checked="list.includes(o)" @change="toggleOption(o, ($event.target as HTMLInputElement).checked)" />
        <span>{{ o }}</span>
      </label>
    </template>
    <template v-else-if="isStringList">
      <div style="display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 6px">
        <span v-for="(item, i) in list" :key="i" class="rz-chip">
          {{ item }}
          <GTIconButton icon="close" variant="unstyled" size="sm" :label="t('Remove')" style="margin-left: 4px" @click="removeItem(i)" />
        </span>
      </div>
      <input :aria-labelledby="labelId"
        v-model="newItem"
        data-own-undo
        class="rz-input"
        :placeholder="t('Add and press Enter')"
        @keydown.enter.prevent="addItem"
        @blur="addItem"
      />
    </template>

    <!-- array of objects (non-block): JSON fallback until a repeater UI lands -->
    <template v-else-if="field.type === 'array'">
      <textarea :aria-labelledby="labelId" class="rz-textarea" style="min-height: 160px; font-family: ui-monospace, monospace" v-model="jsonText" data-own-undo @blur="commitJson" />
      <p v-if="jsonError" class="rz-field__hint" style="color: var(--rz-danger)">{{ jsonError }}</p>
      <p class="rz-field__hint">{{ t('Array field. A repeater UI will follow in a later increment.') }}</p>
    </template>

    <p v-else class="rz-field__hint">{{ t('Unknown field type: {type}', { type: field.type }) }}</p>
    <TextCount v-if="longest !== undefined" :id="countId" :value="isI18nScalar ? i18nText : scalar" :max="longest" />
    <div v-if="broken.length" :id="brokenId" class="rz-field__hint rz-field__broken">
      <p v-for="b in broken" :key="b">{{ b }}</p>
    </div>
    <p v-if="missing" class="rz-field__hint rz-field__missing">{{ missingText }}</p>
    <p v-if="field.help" class="rz-field__hint">{{ field.help }}</p>
  </component>
</template>

<style scoped>
fieldset.rz-field {
  min-width: 0;
  margin-inline: 0;
  padding: 0;
  border: 0;
}
.rz-field__broken {
  color: var(--rz-danger);
}
.rz-field__broken p {
  margin: 0;
}
.rz-field--on > .rz-field__label {
  color: var(--rz-primary);
}
</style>
