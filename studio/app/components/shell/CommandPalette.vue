<script setup lang="ts">
// ⌘K, "Go to" (US-R103, US-R104): one box over the project's pages, its
// sections, the other projects and the actions. Typing filters every group;
// ↑ ↓ move and wrap, Enter or a click opens. Esc, the close box, a click
// outside or ⌘K again closes it (GTModal does the first three).
//
// TODO(grundtone): GTCommandPalette, asked of the grundtone line lead
// (2026-12-20). GTInput passes no attributes to its <input>, so it cannot be
// the combobox here; GTSearchField's suggestions are not grouped. The window
// is GTModal; the box and the list are local until the palette ships.
import { GTIcon, GTModal } from '@grundtone/vue'
import type { Document } from '~/composables/useResonans'
import {
  filterPalette,
  moveSelection,
  paletteActions,
  paletteGroupLabel,
  palettePages,
  paletteProjects,
  paletteSections,
  type PaletteGroup,
  type PaletteItem,
} from '~/utils/shell'

const { t } = useT()
const shell = useShell()
const ws = useWorkspace()
const editor = useEditorCommands()
const uid = useId()

const query = ref('')
const selected = ref(0)
const input = ref<HTMLInputElement | null>(null)

// The project's pages: listed when the palette opens, as the list call
// returns them for this person. Failing, the other groups still work and the
// palette says search is not available.
const docs = ref<Document[]>([])
const searching = ref(false)
const searchFailed = ref(false)
async function loadPages() {
  docs.value = []
  searchFailed.value = false
  if (!ws.projectOpen.value) return
  searching.value = true
  try {
    const api = useResonans()
    const sch = await api.schema()
    const lists = await Promise.all(sch.docTypes.map((d) => api.listDocuments(d.type)))
    docs.value = lists.flat()
  } catch {
    searchFailed.value = true
  } finally {
    searching.value = false
  }
}

watch(
  () => shell.palette.value,
  async (open) => {
    if (!open) return
    query.value = ''
    selected.value = 0
    void loadPages()
    // GTModal focuses its first control (the close box); the box comes first.
    await nextTick()
    requestAnimationFrame(() => input.value?.focus())
  },
)

const ctx = computed(() => ({
  role: ws.role.value,
  projectOpen: ws.projectOpen.value,
  canCreateOrg: ws.canCreateOrg.value,
  documentOpen: editor.has('publish'),
}))

const all = computed<PaletteItem[]>(() => [
  ...palettePages(docs.value),
  ...paletteSections(t, ctx.value),
  ...paletteProjects(ws.orgs.value, ws.project.value?.id ?? null),
  ...paletteActions(t, ctx.value),
])
const results = computed(() => filterPalette(all.value, query.value))
watch(query, () => (selected.value = 0))

/** The rows with a group label before the first row of each group. */
const rows = computed(() =>
  results.value.map((item, i) => ({ item, i, label: i === 0 || results.value[i - 1]!.group !== item.group ? paletteGroupLabel(t, item.group as PaletteGroup) : null })),
)
const optionId = (i: number) => `${uid}-opt-${i}`

function onKey(e: KeyboardEvent) {
  const n = results.value.length
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    e.preventDefault()
    selected.value = moveSelection(selected.value, e.key === 'ArrowDown' ? 1 : -1, n)
    void nextTick(() => document.getElementById(optionId(selected.value))?.scrollIntoView({ block: 'nearest' }))
  } else if (e.key === 'Enter' && n) {
    e.preventDefault()
    void shell.openPaletteItem(results.value[selected.value]!)
  }
}

function close(v: boolean) {
  if (!v) shell.palette.value = false
}
</script>

<template>
  <GTModal :open="shell.palette.value" :title="t('Go to')" :close-label="t('Close')" transition="none" @update:open="close">
    <div class="rz-pal">
      <div class="rz-pal__in">
        <GTIcon name="search" size="sm" />
        <input
          ref="input"
          v-model="query"
          type="text"
          role="combobox"
          :aria-label="t('Search pages, projects and actions')"
          :placeholder="t('Search pages, projects and actions')"
          aria-autocomplete="list"
          aria-expanded="true"
          :aria-controls="`${uid}-list`"
          :aria-activedescendant="results.length ? optionId(selected) : undefined"
          autocomplete="off"
          spellcheck="false"
          @keydown="onKey"
        />
      </div>
      <div :id="`${uid}-list`" class="rz-pal__res" role="listbox" :aria-label="t('Results')">
        <template v-for="row in rows" :key="row.item.key">
          <div v-if="row.label" class="rz-pal__lbl" role="presentation">{{ row.label }}</div>
          <div
            :id="optionId(row.i)"
            role="option"
            class="rz-pal__opt"
            :class="{ on: row.i === selected }"
            :aria-selected="row.i === selected"
            @mouseenter="selected = row.i"
            @mousedown.prevent
            @click="shell.openPaletteItem(row.item)"
          >
            <GTIcon :name="row.item.icon" size="sm" />
            <span>{{ row.item.title }}</span>
            <span v-if="row.item.detail" class="rz-pal__detail">{{ row.item.detail }}</span>
            <span class="rz-pal__space" />
            <ShellStatusLamp v-if="row.item.lamp" :state="row.item.lamp" :label="row.item.lamp === 'published' ? t('Published') : t('Draft')" />
          </div>
        </template>
        <p v-if="!results.length" class="rz-pal__empty" role="status">{{ t('Nothing found') }}</p>
      </div>
      <p v-if="searching" class="rz-pal__note" role="status">{{ t('Searching…') }}</p>
      <p v-else-if="searchFailed" class="rz-pal__note" role="status">{{ t('Search is not available, try again') }}</p>
      <div class="rz-pal__foot" aria-hidden="true">
        <span><ShellKeycap k="↑" /> <ShellKeycap k="↓" /> {{ t('move') }}</span>
        <span><ShellKeycap k="↵" /> {{ t('open') }}</span>
        <span><ShellKeycap k="esc" /> {{ t('close') }}</span>
      </div>
    </div>
  </GTModal>
</template>

<style scoped>
.rz-pal__in {
  height: 48px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 16px;
  border-bottom: 1px solid var(--rz-border);
  color: var(--rz-text-muted);
}
.rz-pal__in input {
  flex: 1;
  border: 0;
  outline: 0;
  font: inherit;
  font-size: 16px;
  background: none;
  color: var(--rz-text);
}
.rz-pal__res {
  max-height: 400px;
  overflow: auto;
  padding: 4px;
}
.rz-pal__lbl {
  font-size: 12px;
  color: var(--rz-text-muted);
  padding: 8px 12px 4px;
}
.rz-pal__opt {
  height: 36px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px;
  border-radius: 4px;
  cursor: pointer;
}
.rz-pal__opt.on {
  background: var(--rz-selection);
  color: var(--rz-on-selection);
}
.rz-pal__detail {
  font: 12px var(--rz-font-mono);
  color: var(--rz-text-muted);
}
.rz-pal__opt.on .rz-pal__detail {
  color: inherit;
}
.rz-pal__space {
  flex: 1;
}
.rz-pal__empty,
.rz-pal__note {
  margin: 0;
  padding: 12px;
  color: var(--rz-text-muted);
  font-size: 13px;
}
.rz-pal__note {
  padding: 4px 16px 8px;
}
.rz-pal__foot {
  display: flex;
  gap: 16px;
  padding: 8px 16px;
  border-top: 1px solid var(--rz-border);
  font-size: 12px;
  color: var(--rz-text-muted);
}
</style>
