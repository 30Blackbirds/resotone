<script setup lang="ts">
// The time zone of a project (US-R041): a list to search by city or by the
// name of the zone, and a button that takes the choice away. GTAutocomplete has
// no such button and does not mark what was searched for; when it can, it takes
// this file's place.
import { GTIconButton } from '@grundtone/vue'
import { useActiveOption } from '~/composables/useActiveOption'
import { highlight } from '~/utils/highlight'
import { allZones, cityOf, findZones } from '~/utils/zonedTime'

defineProps<{ errorText?: string; disabled?: boolean }>()
const zone = defineModel<string>({ required: true })
const { t } = useT()

const ZONES = allZones()
const open = ref(false)
/** What was typed since the list was opened. */
const q = ref('')
const typed = ref(false)
const box = useTemplateRef<HTMLInputElement>('box')
const list = useTemplateRef<HTMLElement>('list')
const uid = useId()

const found = computed(() => (open.value ? findZones(ZONES, q.value) : []))
const options = computed(() => found.value.map(({ zone: name, city }) => ({ name, city: highlight(city, q.value.trim()) })))
const { active, show, onKey: onListKey, listId, optionId } = useActiveOption({ count: () => found.value.length, list, choose: (i) => choose(found.value[i]!.zone) })

function start() {
  if (open.value) return
  q.value = ''
  typed.value = false
  open.value = true
  active.value = Math.max(0, found.value.findIndex((z) => z.zone === zone.value))
  show()
  void nextTick(() => list.value?.scrollIntoView?.({ block: 'nearest' }))
}
/** Opened by hand the name is marked, so that typing replaces it. */
function browse() {
  if (open.value) return
  start()
  void nextTick(() => box.value?.select())
}
function choose(name: string) {
  zone.value = name
  open.value = false
}
function onInput(e: Event) {
  const text = (e.target as HTMLInputElement).value
  start()
  typed.value = true
  q.value = text
  active.value = found.value.length ? 0 : -1
  show()
}
/** Leaving the box keeps the choice there was; an emptied box is no choice. */
function leave() {
  if (open.value && typed.value && !q.value.trim()) zone.value = ''
  open.value = false
}
function clear() {
  choose('')
  void nextTick(() => box.value?.focus())
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && open.value) {
    // The window this is in closes on the next one.
    e.stopPropagation()
    e.preventDefault()
    open.value = false
  } else if (!open.value && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
    e.preventDefault()
    browse()
  } else if (open.value) onListKey(e)
}
const shown = computed(() => (open.value && typed.value ? q.value : cityOf(zone.value)))
const wide = computed(() => open.value || !zone.value)
</script>

<template>
  <div class="tz">
    <label class="rz-field__label" :for="`${uid}-box`">{{ t('Time zone') }}</label>
    <div class="rz-input tz__box" :class="{ 'tz__box--bad': errorText, 'tz__box--off': disabled }" @mousedown.self.prevent="box?.focus()">
      <input
        :id="`${uid}-box`"
        ref="box"
        class="tz__in"
        :class="{ 'tz__in--wide': wide }"
        :style="wide ? undefined : { width: `${shown.length + 1}ch` }"
        type="text"
        role="combobox"
        aria-autocomplete="list"
        autocomplete="off"
        spellcheck="false"
        name="time-zone"
        :placeholder="t('Search for a city')"
        :disabled="disabled"
        :aria-expanded="open && found.length > 0"
        :aria-controls="open && found.length ? listId : undefined"
        :aria-activedescendant="open && active >= 0 ? optionId(active) : undefined"
        :aria-describedby="`${uid}-help`"
        :aria-invalid="!!errorText || undefined"
        :value="shown"
        @click="browse"
        @input="onInput"
        @keydown="onKey"
        @blur="leave"
      />
      <span v-if="!wide" class="tz__zone">{{ zone }}</span>
      <GTIconButton v-if="zone && !disabled" class="tz__clear" icon="close" variant="unstyled" size="sm" :label="t('Clear the time zone')" @click="clear" />
    </div>
    <ul v-if="open && found.length" :id="listId" ref="list" class="tz__list" role="listbox" :aria-label="t('Time zone')">
      <li
        v-for="({ name, city }, i) in options"
        :id="optionId(i)"
        :key="name"
        class="rz-option"
        :class="{ 'rz-option--on': i === active }"
        role="option"
        :aria-selected="i === active"
        @mousedown.prevent
        @click="choose(name)"
      >
        <span>{{ city.before }}<mark v-if="city.hit">{{ city.hit }}</mark>{{ city.after }}{{ ' ' }}<span class="rz-option__more">{{ name }}</span></span>
      </li>
    </ul>
    <p role="status" class="rz-field__hint tz__none">
      <template v-if="open && !found.length">{{ t('No time zone is called "{text}". Search for a large city in it, by its English name.', { text: q.trim() }) }}</template>
    </p>
    <p :id="`${uid}-help`" class="rz-field__hint" :class="{ tz__error: errorText }">{{ errorText || t('Dates with a time and Publish later use it. Empty: each person sees their own time zone') }}</p>
  </div>
</template>

<style scoped>
.tz {
  position: relative;
}
/* As the labels of Grundtone's fields beside it. */
.tz .rz-field__label {
  font-size: var(--font-size-sm);
}
.tz__box {
  display: flex;
  align-items: center;
  min-height: 40px;
  padding-block: 0;
  cursor: text;
}
.tz__box:focus-within {
  outline: 2px solid var(--rz-focus);
  outline-offset: 1px;
}
.tz__box--bad {
  border-color: var(--rz-danger);
}
.tz__box--off {
  opacity: 0.6;
}
.tz__in {
  min-width: 0;
  max-width: 70%;
  padding: 0;
  border: 0;
  outline: 0;
  background: none;
  color: inherit;
  font: inherit;
}
.tz__in--wide {
  flex: 1;
  max-width: none;
}
.tz__in::placeholder {
  color: var(--rz-text-muted);
}
.tz__zone {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  color: var(--rz-text-muted);
  text-overflow: ellipsis;
  white-space: nowrap;
  pointer-events: none;
}
.tz__clear {
  flex: none;
}
.tz__list {
  position: absolute;
  z-index: 5;
  inset-inline: 0;
  max-height: 264px;
  margin: 4px 0 0;
  padding: 4px;
  overflow-y: auto;
  list-style: none;
  border: 1px solid var(--rz-ink);
  border-radius: var(--rz-radius);
  background: var(--rz-bg);
}
.tz__none:empty {
  display: none;
}
.tz__error {
  color: var(--rz-danger);
}
</style>
