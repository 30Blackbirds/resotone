<script setup lang="ts">
// Chooses from a list with more choices than a drop-down can hold (US-R254):
// a box to search in, with the first choices that match under it. The search is
// the server's. One choice is shown in the box; several are shown over it.
// GTAutocomplete has no way to take a choice away and no place for a search
// that failed.
import { debounce } from '@grundtone/utils'
import { GTAlert, GTButton, GTIconButton, GTTag } from '@grundtone/vue'
import { useActiveOption } from '~/composables/useActiveOption'
import type { Choice } from '~/utils/fieldOptions'
import { highlight } from '~/utils/highlight'

/** How many are shown at a time. */
const MOST = 20

const props = defineProps<{
  picked: string[]
  several?: boolean
  /** The id of what names the box. */
  labelledBy: string
  nameOf: (value: string) => string
  isGone: (value: string) => boolean
  find: (search: string, limit: number) => Promise<{ choices: Choice[]; total: number }>
  required?: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{ change: [picked: string[]] }>()
const { t } = useT()

const open = ref(false)
/** What was typed since the list was opened; null before that. */
const typed = ref<string | null>(null)
const found = shallowRef<{ q: string; choices: Choice[]; total: number }>()
const failed = ref(false)
const box = useTemplateRef<HTMLInputElement>('box')
const list = useTemplateRef<HTMLElement>('list')

const items = computed(() => (open.value && !failed.value ? (found.value?.choices ?? []) : []))
const options = computed(() => items.value.map((c) => ({ ...c, name: highlight(c.label, found.value!.q) })))
const { active, show, onKey: onListKey, listId, optionId } = useActiveOption({ count: () => items.value.length, list, choose: (i) => choose(items.value[i]!.value) })

const named = (value: string) => (props.isGone(value) ? t('{value} (no longer a choice)', { value: props.nameOf(value) }) : props.nameOf(value))
const wrong = computed(() => props.picked.some(props.isGone))
const shown = computed(() => typed.value ?? (props.several || !props.picked.length ? '' : named(props.picked[0]!)))
const count = computed(() => {
  if (!open.value || failed.value) return ''
  if (!found.value) return t('One moment…')
  const { q, choices, total } = found.value
  if (!choices.length) return t('No choice is called “{text}”', { text: q })
  return total > choices.length ? t('The first {n} of {total}. Write more to find others.', { n: choices.length, total }) : ''
})

let latest = 0
async function search() {
  const mine = ++latest
  const q = (typed.value ?? '').trim()
  try {
    const { choices, total } = await props.find(q, MOST)
    if (mine !== latest) return // a slow answer to an older question
    found.value = { q, choices, total }
    failed.value = false
    active.value = choices.length ? 0 : -1
    show()
  } catch {
    if (mine === latest) failed.value = true
  }
}
const later = debounce(search, 200)
onBeforeUnmount(() => {
  latest++
  later.cancel()
})

function start() {
  if (open.value || props.disabled) return
  open.value = true
  void search()
  // The name is marked, so that typing replaces it.
  void nextTick(() => box.value?.select())
}
function close() {
  open.value = false
  typed.value = null
  latest++
  later.cancel()
}
function onInput(e: Event) {
  open.value = true
  typed.value = (e.target as HTMLInputElement).value
  // An answer on its way is to an older question from now on.
  latest++
  active.value = -1
  later()
}
function choose(value: string) {
  close()
  if (!props.several) return emit('change', [value])
  emit('change', props.picked.includes(value) ? props.picked.filter((v) => v !== value) : [...props.picked, value])
}
function remove(value: string) {
  emit('change', props.picked.filter((v) => v !== value))
  box.value?.focus()
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape' && open.value) {
    // The window this is in closes on the next one.
    e.stopPropagation()
    e.preventDefault()
    close()
  } else if (!open.value && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
    e.preventDefault()
    start()
  } else if (open.value) onListKey(e)
}
</script>

<template>
  <div class="cs">
    <ul v-if="several && picked.length" class="cs__picked">
      <li v-for="value in picked" :key="value">
        <GTTag :label="named(value)" size="sm" :dismissible="!disabled" :remove-label="(name: string) => t('Remove {name}', { name })" @dismiss="remove(value)" />
      </li>
    </ul>
    <div class="cs__box">
      <input
        ref="box"
        class="rz-input"
        :class="{ 'cs--wrong': wrong }"
        type="text"
        role="combobox"
        aria-autocomplete="list"
        autocomplete="off"
        spellcheck="false"
        data-own-undo
        :placeholder="several ? t('Search and add') : t('Search and choose')"
        :aria-labelledby="labelledBy"
        :aria-required="required || undefined"
        :aria-invalid="wrong || undefined"
        :aria-expanded="items.length > 0"
        :aria-controls="items.length ? listId : undefined"
        :aria-activedescendant="items.length && active >= 0 ? optionId(active) : undefined"
        :disabled="disabled"
        :value="shown"
        @click="start"
        @input="onInput"
        @keydown="onKey"
        @blur="close"
      />
      <GTIconButton v-if="!several && picked.length && !disabled" class="cs__clear" icon="close" variant="unstyled" size="sm" :label="t('Clear the choice')" @click="remove(picked[0]!)" />
    </div>
    <ul v-if="items.length" :id="listId" ref="list" class="cs__list" role="listbox" :aria-labelledby="labelledBy" :aria-multiselectable="several || undefined">
      <li
        v-for="(c, i) in options"
        :id="optionId(i)"
        :key="c.value"
        class="rz-option"
        :class="{ 'rz-option--on': i === active }"
        role="option"
        :aria-selected="picked.includes(c.value)"
        @mousedown.prevent
        @click="choose(c.value)"
      >
        <span>{{ c.name.before }}<mark v-if="c.name.hit">{{ c.name.hit }}</mark>{{ c.name.after }}<template v-if="c.value !== c.label">{{ ' ' }}<span class="rz-option__more">{{ c.value }}</span></template></span>
      </li>
    </ul>
    <GTAlert v-if="open && failed" variant="error" role="alert">
      {{ t('The search failed.') }} <GTButton type="button" size="sm" variant="link" @mousedown.prevent @click="search">{{ t('Try again') }}</GTButton>
    </GTAlert>
    <p role="status" class="rz-field__hint cs__said">{{ count }}</p>
  </div>
</template>

<style scoped>
.cs {
  position: relative;
}
.cs__picked {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin: 0 0 8px;
  padding: 0;
  list-style: none;
}
.cs__box {
  position: relative;
}
.cs__box .rz-input {
  width: 100%;
  padding-inline-end: 36px;
  text-overflow: ellipsis;
}
.cs__clear {
  position: absolute;
  inset-block: 0;
  inset-inline-end: 4px;
  margin-block: auto;
}
.cs--wrong,
.cs--wrong:hover {
  border-color: var(--rz-danger);
}
.cs__list {
  max-height: 264px;
  margin: 4px 0 0;
  padding: 4px;
  overflow-y: auto;
  list-style: none;
  border: 1px solid var(--rz-ink);
  border-radius: var(--rz-radius);
  background: var(--rz-bg);
}
.cs__said:empty {
  display: none;
}
</style>
