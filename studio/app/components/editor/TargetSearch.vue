<script setup lang="ts">
// Finds a document by its title or address (US-R235): a search box with what
// it finds under it, each with its lamp, title, address and type. The search is
// the server's. GTAutocomplete shows a text for each suggestion and no lamp;
// when it can show more, it takes this file's place.
import { debounce } from '@grundtone/utils'
import { GTAlert, GTButton } from '@grundtone/vue'
import EditorStatusLamp from '~/components/editor/StatusLamp.vue'
import { placeOf } from '~/utils/editor/targets'
import type { TreeItem } from '~/utils/editor/types'

const props = defineProps<{
  /** What the search box is called. */
  label: string
  /** The only types to find; none is any page. */
  types?: string[]
  /** Not offered, since they are chosen already. */
  without?: string[]
  /** What can be chosen here, under the results. */
  note?: string
}>()
const emit = defineEmits<{ choose: [item: TreeItem] }>()

/** How many are shown at a time. */
const MOST = 20

const { t } = useT()
const { editor } = useResonans()
const q = ref('')
const found = shallowRef<{ q: string; items: TreeItem[]; total: number }>()
const failed = ref(false)
/** The result Enter chooses; -1 while an answer is awaited. */
const active = ref(-1)
const list = useTemplateRef<HTMLElement>('list')
const uid = useId()
const optionId = (i: number) => `${uid}-${i}`

let latest = 0
async function search() {
  const mine = ++latest
  // Addresses are shown with a slash in front, which is no part of them.
  const text = q.value.trim().replace(/^\//, '')
  const without = props.without ?? []
  try {
    const { documents, total } = await editor.findDocuments({ q: text, type: props.types, globals: !!props.types, limit: Math.min(MOST + without.length, 200) })
    if (mine !== latest) return // a slow answer to an older question
    const items = documents.filter((d) => !without.includes(d.id))
    // When all of them are here, so are the ones left out.
    found.value = { q: text, items: items.slice(0, MOST), total: documents.length === total ? items.length : total }
    failed.value = false
    active.value = items.length ? 0 : -1
  } catch {
    if (mine === latest) failed.value = true
  }
}
const later = debounce(search, 200)
function onInput(e: Event) {
  q.value = (e.target as HTMLInputElement).value
  // An answer on its way is to an older question from now on.
  latest++
  active.value = -1
  later()
}
void search()
onBeforeUnmount(() => {
  latest++
  later.cancel()
})

const items = computed(() => (failed.value ? [] : (found.value?.items ?? [])))
const count = computed(() => {
  const { items: shown, total } = found.value!
  if (total > shown.length) return t('The first {n} of {total}. Write more to find others.', { n: shown.length, total })
  if (props.types) return shown.length === 1 ? t('1 document') : t('{n} documents', { n: shown.length })
  return shown.length === 1 ? t('{n} page', { n: 1 }) : t('{n} pages', { n: shown.length })
})

/** A title in three parts: before what was searched for, that, and after it. */
function parts(title: string, text: string) {
  const at = text ? title.toLowerCase().indexOf(text.toLowerCase()) : -1
  return at < 0 ? { before: title } : { before: title.slice(0, at), hit: title.slice(at, at + text.length), after: title.slice(at + text.length) }
}
const options = computed(() => items.value.map((item) => ({ item, title: parts(item.title || item.slug, found.value!.q) })))

function go(to: number) {
  const n = items.value.length
  if (!n || active.value < 0) return
  active.value = (to + n) % n
  void nextTick(() => list.value?.children[active.value]?.scrollIntoView?.({ block: 'nearest' }))
}
const KEYS: Record<string, () => void> = {
  ArrowDown: () => go(active.value + 1),
  ArrowUp: () => go(active.value - 1),
  Home: () => go(0),
  End: () => go(-1),
  Enter: () => {
    const item = items.value[active.value]
    if (item) emit('choose', item)
  },
}
function onKey(e: KeyboardEvent) {
  const act = !e.isComposing && KEYS[e.key]
  if (!act) return
  e.preventDefault()
  act()
}
</script>

<template>
  <div>
    <input
      class="rz-input"
      type="text"
      role="combobox"
      aria-autocomplete="list"
      autocomplete="off"
      data-own-undo
      :aria-label="label"
      :placeholder="label"
      :aria-expanded="items.length > 0"
      :aria-controls="items.length ? `${uid}-list` : undefined"
      :aria-activedescendant="active >= 0 && items.length ? optionId(active) : undefined"
      :value="q"
      @input="onInput"
      @keydown="onKey"
    />
    <ul v-if="items.length" :id="`${uid}-list`" ref="list" class="ts__list" role="listbox" :aria-label="label">
      <li
        v-for="({ item, title }, i) in options"
        :id="optionId(i)"
        :key="item.id"
        class="ts__option"
        :class="{ 'ts__option--on': i === active }"
        role="option"
        :aria-selected="i === active"
        @mousedown.prevent
        @click="emit('choose', item)"
      >
        <EditorStatusLamp :status="item.status" dot-only />
        <span class="ts__text">
          <span>{{ title.before }}<mark v-if="title.hit">{{ title.hit }}</mark>{{ title.after }}</span>
          <span class="ts__place">{{ placeOf(item) }}</span>
        </span>
      </li>
    </ul>
    <GTAlert v-if="failed" class="ts__said" variant="error" role="alert">
      {{ t('The search failed.') }} <GTButton type="button" size="sm" variant="link" @click="search">{{ t('Try again') }}</GTButton>
    </GTAlert>
    <div role="status" class="ts__said" :class="{ 'rz-visually-hidden': note && items.length }">
      <template v-if="!found && !failed">{{ t('One moment…') }}</template>
      <template v-else-if="items.length">{{ count }}</template>
      <template v-else-if="found && !failed">
        <b v-if="found.q">{{ types ? t('Nothing here is called “{text}”', { text: found.q }) : t('No page is called “{text}”', { text: found.q }) }}</b>
        <b v-else>{{ without?.length ? t('Nothing more to choose') : t('Nothing to choose yet') }}</b>
        <span v-if="found.q">{{ t('Search by title or address.') }}</span>
      </template>
    </div>
    <p v-if="note" class="ts__said">{{ note }}</p>
  </div>
</template>

<style scoped>
.ts__list {
  max-height: 264px;
  margin: 8px 0 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}
.ts__option {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 8px;
  border-radius: 6px;
  cursor: pointer;
}
.ts__option:hover {
  background: var(--rz-selection-soft);
}
.ts__option--on,
.ts__option--on:hover,
.ts__option--on .ts__place {
  background: var(--rz-selection);
  color: var(--rz-on-selection);
}
.ts__text {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  overflow-wrap: anywhere;
}
.ts__text mark {
  background: none;
  color: inherit;
  font-weight: 700;
  text-decoration: underline;
  text-underline-offset: 3px;
}
.ts__place,
.ts__said {
  font-size: 13px;
  color: var(--rz-text-muted);
}
.ts__said {
  display: flex;
  flex-direction: column;
  gap: 4px;
  margin: 8px 8px 0;
}
.ts__said b {
  color: var(--rz-text);
}
</style>
