<script setup lang="ts">
import { GTIcon } from '@grundtone/vue'
import FieldForm from '~/components/editor/FieldForm.vue'
import LinkField from '~/components/editor/LinkField.vue'
import OptionField from '~/components/editor/OptionField.vue'
import { CONTENT_LOCALES, fieldLabel, MARK_EMPTY } from '~/utils/components'
import { filledIn } from '~/utils/fieldLayout'
import type { BlockType, Field } from '~/composables/useResonans'

// SchemaField renders ONE schema field into an input, driven entirely by the
// field definition (type + i18n). This is the core of the schema-driven editor:
// no content type is hardcoded. Scalars + i18n render as inputs; `richtext` uses
// the rich-text editor; `blocks` uses the visual BlockEditor. `array`
// still falls back to a validated JSON editor (next increment). blockDefs is the
// schema block-registry, threaded down so BlockEditor can render nested blocks.
// `path` is the field's location in the document body ("seoTitle",
// "body.2.heading"). Visual editing uses it to jump from a click in the preview
// to this field; it is optional so the field still works outside the editor.
const { t } = useT()
// locale: show a translated field in this language only (a language menu
// outside chooses it); without it every language is shown.
const props = defineProps<{ field: Field; modelValue: unknown; blockDefs?: BlockType[]; path?: string; locale?: string }>()
const emit = defineEmits<{ 'update:modelValue': [unknown] }>()

// The field's label as editors see it; every input of the field is named by it.
const fieldName = computed(() => fieldLabel(props.field))
const labelId = useId()
const shownLocales = computed(() => (props.locale ? [props.locale] : [...CONTENT_LOCALES]))

// The field is empty and blocks publishing (US-R132).
const markEmpty = inject(MARK_EMPTY, null)
const { info } = useInstallation()
const missing = computed(
  () =>
    !!markEmpty?.value &&
    !!props.field.required &&
    props.field.type !== 'component' && // its own fields are what is empty
    !filledIn(props.field, props.modelValue, info.value?.defaultLocale),
)

// i18n string/text render as per-locale inputs; i18n richtext gets its own
// per-locale rich-text editors (handled separately below).
const isI18nScalar = computed(
  () => !!props.field.i18n && ['string', 'text'].includes(props.field.type),
)
const isI18nRich = computed(() => !!props.field.i18n && props.field.type === 'richtext')

function set(v: unknown) {
  emit('update:modelValue', v)
}

// i18n value is a locale-keyed object; read/write one locale.
function i18nVal(loc: string): string {
  const o = props.modelValue as Record<string, string> | undefined
  return (o && typeof o === 'object' ? o[loc] : '') ?? ''
}
// A text that is emptied is no value, so it does not stand in the way of
// another type for the field later (US-R219).
function setI18n(loc: string, v: string) {
  const o = { ...((props.modelValue as Record<string, string>) || {}) }
  if (v) o[loc] = v
  else delete o[loc]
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

// asset: the value is the asset id, or {asset, alt} when the field carries its
// own alt text. The alt box is offered for document-level fields only (an image
// block has its own translated alt field next to the asset).
const assetId = computed(() => {
  const v = props.modelValue as { asset?: string } | string | undefined
  return typeof v === 'string' ? v : (v?.asset ?? '')
})
const assetAlt = computed(() => {
  const v = props.modelValue as { alt?: unknown } | string | undefined
  return typeof v === 'object' && v && typeof v.alt === 'string' ? v.alt : ''
})
// A translated alt (set through the API) is kept as it is, not edited here.
const assetAltLocked = computed(() => {
  const v = props.modelValue as { alt?: unknown } | string | undefined
  return typeof v === 'object' && !!v && typeof v.alt === 'object' && v.alt !== null
})
const showAssetAlt = computed(() => props.field.type === 'asset' && !props.path?.includes('.'))
function setAsset(id: string, alt: string) {
  if (assetAltLocked.value) {
    set({ ...(props.modelValue as object), asset: id })
    return
  }
  set(alt ? { asset: id, alt } : id)
}

// A gallery (several files, US-R228): a list of file ids, in order.
const gallery = computed(() =>
  (Array.isArray(props.modelValue) ? props.modelValue : []).map((v) =>
    typeof v === 'string' ? v : ((v as { asset?: string } | null)?.asset ?? ''),
  ),
)
function setGallery(i: number, id: string) {
  const next = Array.isArray(props.modelValue) ? [...props.modelValue] : []
  if (id) next[i] = id
  else next.splice(i, 1)
  set(next)
}

// The one component a Component field holds (US-R233).
const component = computed(() => props.blockDefs?.find((b) => b.name === props.field.component))
const componentValue = computed(() => (props.modelValue && typeof props.modelValue === 'object' ? (props.modelValue as Record<string, unknown>) : {}))
function setInside(name: string, v: unknown) {
  set({ ...componentValue.value, _type: props.field.component, [name]: v })
}

// A reference says which types it takes: several, or the older single one.
const refTypes = computed(() => (props.field.refs?.length ? props.field.refs : [props.field.ref ?? '']).join(', '))

// datetime: the form uses a local `datetime-local` input; the stored value is
// RFC 3339 (UTC). An unparseable stored value shows as empty rather than throwing.
const datetimeLocal = computed(() => {
  const d = new Date(scalar.value)
  if (!scalar.value || Number.isNaN(d.getTime())) return ''
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
})
function setDatetime(v: string) {
  const d = new Date(v)
  set(v && !Number.isNaN(d.getTime()) ? d.toISOString() : undefined)
}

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
  <div class="rz-field" :data-field-path="path">
    <label :id="labelId" class="rz-field__label">
      {{ fieldName }}
      <span v-if="field.required" style="color: var(--rz-danger)">*</span>
      <span class="rz-chip" v-if="field.i18n">i18n</span>
      <span class="rz-chip">{{ field.type }}</span>
    </label>

    <!-- i18n scalar: one input per locale -->
    <template v-if="isI18nScalar">
      <div v-for="loc in shownLocales" :key="loc" style="margin-bottom: 6px">
        <textarea :aria-label="`${fieldName} (${loc})`"
          v-if="field.type !== 'string'"
          class="rz-textarea"
          :placeholder="loc"
          :value="i18nVal(loc)"
          @input="setI18n(loc, ($event.target as HTMLTextAreaElement).value)"
        />
        <input :aria-label="`${fieldName} (${loc})`"
          v-else
          class="rz-input"
          :placeholder="loc"
          :value="i18nVal(loc)"
          @input="setI18n(loc, ($event.target as HTMLInputElement).value)"
        />
      </div>
    </template>

    <!-- i18n richtext: one rich-text editor per locale -->
    <template v-else-if="isI18nRich">
      <div v-for="loc in shownLocales" :key="loc" style="margin-bottom: 8px">
        <div class="rz-field__hint" style="margin-bottom: 3px">{{ loc }}</div>
        <RichTextField :model-value="i18nVal(loc)" @update:model-value="(v: string) => setI18n(loc, v)" />
      </div>
    </template>

    <!-- non-i18n richtext -->
    <RichTextField
      v-else-if="field.type === 'richtext'"
      :model-value="scalar"
      @update:model-value="(v: unknown) => set(v)"
    />

    <!-- non-i18n scalars -->
    <input :aria-labelledby="labelId"
      v-else-if="field.type === 'string'"
      class="rz-input"
      :type="field.format === 'email' ? 'email' : 'text'"
      :value="scalar"
      @input="set(($event.target as HTMLInputElement).value || undefined)"
    />
    <textarea :aria-labelledby="labelId"
      v-else-if="field.type === 'text'"
      class="rz-textarea"
      :value="scalar"
      @input="set(($event.target as HTMLTextAreaElement).value || undefined)"
    />
    <input :aria-labelledby="labelId"
      v-else-if="field.type === 'number'"
      class="rz-input"
      type="number"
      :value="scalar"
      @input="set(($event.target as HTMLInputElement).value === '' ? undefined : Number(($event.target as HTMLInputElement).value))"
    />
    <input :aria-labelledby="labelId"
      v-else-if="field.type === 'date' && !field.includeTime"
      :min="field.earliest"
      :max="field.latest"
      class="rz-input"
      type="date"
      :value="scalar"
      @input="set(($event.target as HTMLInputElement).value || undefined)"
    />
    <input :aria-labelledby="labelId"
      v-else-if="field.type === 'datetime' || field.type === 'date'"
      class="rz-input"
      type="datetime-local"
      :value="datetimeLocal"
      @input="setDatetime(($event.target as HTMLInputElement).value)"
    />
    <template v-else-if="field.type === 'url'">
      <input :aria-labelledby="labelId"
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
    <LinkField v-else-if="field.type === 'link'" :field="field" :name="fieldName" :model-value="modelValue" @update:model-value="set" />
    <div v-else-if="field.type === 'component'" class="rz-field__inside">
      <FieldForm
        v-if="component"
        :fields="component.fields"
        :values="componentValue"
        :block-defs="blockDefs"
        :path="path"
        :locale="locale"
        @update="setInside"
      />
      <p v-else class="rz-field__hint">{{ t('unknown block, not in the schema') }}</p>
    </div>
    <label v-else-if="field.type === 'boolean'" style="display: flex; gap: 8px; align-items: center">
      <input
        type="checkbox"
        :checked="!!modelValue"
        @change="set(($event.target as HTMLInputElement).checked)"
      />
      <span>{{ fieldName }}</span>
    </label>
    <div v-else-if="field.type === 'asset' && field.multiple" class="rz-field__gallery">
      <EditorAssetPicker
        v-for="(id, i) in [...gallery, '']"
        :key="`${i}-${id}`"
        :model-value="id"
        :require-alt="field.requireAlt"
        @update:model-value="(v: string) => setGallery(i, v)"
      />
    </div>
    <template v-else-if="field.type === 'asset'">
      <EditorAssetPicker :model-value="assetId" :require-alt="field.requireAlt && !assetAlt" @update:model-value="(id: string) => setAsset(id, assetAlt)" />
      <input
        v-if="showAssetAlt && !assetAltLocked"
        class="rz-input"
        style="margin-top: 6px"
        :placeholder="t('Alt text (describe the image)')"
        :aria-label="t('Alt text (describe the image)')"
        :value="assetAlt"
        @input="setAsset(assetId, ($event.target as HTMLInputElement).value)"
      />
    </template>
    <input :aria-labelledby="labelId"
      v-else-if="field.type === 'reference'"
      class="rz-input"
      :placeholder="t('{ref} id', { ref: refTypes })"
      :value="scalar"
      @input="set(($event.target as HTMLInputElement).value)"
    />

    <!-- blocks: visual block editor -->
    <BlockEditor
      v-else-if="field.type === 'blocks'"
      :model-value="modelValue"
      :allow="field.allow"
      :block-defs="blockDefs || []"
      :path="path"
      :locale="locale"
      @update:model-value="(v: unknown) => set(v)"
    />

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
          <button type="button" :aria-label="t('Remove')" style="margin-left: 4px" @click="removeItem(i)"><GTIcon name="close" size="sm" /></button>
        </span>
      </div>
      <input :aria-labelledby="labelId"
        v-model="newItem"
        class="rz-input"
        :placeholder="t('Add and press Enter')"
        @keydown.enter.prevent="addItem"
        @blur="addItem"
      />
    </template>

    <!-- array of objects (non-block): JSON fallback until a repeater UI lands -->
    <template v-else-if="field.type === 'array'">
      <textarea :aria-labelledby="labelId" class="rz-textarea" style="min-height: 160px; font-family: ui-monospace, monospace" v-model="jsonText" @blur="commitJson" />
      <p v-if="jsonError" class="rz-field__hint" style="color: var(--rz-danger)">{{ jsonError }}</p>
      <p class="rz-field__hint">{{ t('Array field. A repeater UI will follow in a later increment.') }}</p>
    </template>

    <p v-else class="rz-field__hint">{{ t('Unknown field type: {type}', { type: field.type }) }}</p>
    <p v-if="missing" class="rz-field__hint rz-field__missing">
      {{ t('{field} is required. The document cannot be published while it is empty.', { field: fieldName }) }}
    </p>
    <p v-if="field.help" class="rz-field__hint">{{ field.help }}</p>
  </div>
</template>

<style scoped>
.rz-field__inside {
  padding-left: 12px;
  border-left: 2px solid var(--rz-border);
}
.rz-field__gallery {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
</style>
