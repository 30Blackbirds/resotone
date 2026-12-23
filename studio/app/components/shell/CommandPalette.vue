<script setup lang="ts">
// ⌘K, "Go to" (US-R103, US-R104): one box over the project's pages, its
// sections, the other projects and the actions. GTCommandPalette filters
// every group as you type, moves and wraps with ↑ ↓, opens with Enter or a
// click, and closes on Esc, the close box or a click outside; ⌘K again
// closes it too (useShellKeys).
import { GTCommandPalette, type CommandPaletteItem } from '@grundtone/vue'
import type { Document } from '~/composables/useResonans'
import { paletteActions, paletteGroups, palettePages, paletteProjects, paletteSections, type PaletteItem } from '~/utils/shell'

const { t } = useT()
const shell = useShell()
const ws = useWorkspace()
const editor = useEditorCommands()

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
  (open) => {
    if (open) void loadPages()
  },
)

const ctx = computed(() => ({
  role: ws.role.value,
  projectOpen: ws.projectOpen.value,
  canCreateOrg: ws.canCreateOrg.value,
  canCreateProject: ws.canCreateProject.value,
  // Not under an overlay: what is published is what is on screen.
  documentOpen: !shell.overlay.value && editor.has('publish'),
}))

const all = computed<PaletteItem[]>(() => [
  ...palettePages(docs.value),
  ...paletteSections(t, ctx.value),
  ...paletteProjects(ws.orgs.value, ws.project.value?.id ?? null),
  ...paletteActions(t, ctx.value),
])
// The keys' spoken names in the interface language (GTKbd's own are Danish).
const keyNames = computed(() => ({ up: t('Arrow up'), down: t('Arrow down'), enter: t('Enter'), esc: t('Escape') }))
const byKey = computed(() => new Map(all.value.map((i) => [i.key, i])))
const groups = computed(() => paletteGroups(t, all.value))

function open(item: CommandPaletteItem) {
  const entry = byKey.value.get(item.id)
  if (entry) void shell.openPaletteItem(entry)
}
</script>

<template>
  <!-- TODO(grundtone): GTCommandPalette (3.9.0) does not follow the dialog
       defaults (plugins/grundtone.ts), so it names the window variant itself. -->
  <GTCommandPalette
    :open="shell.palette.value"
    :groups="groups"
    :loading="searching"
    :error="searchFailed"
    :title="t('Go to')"
    variant="window"
    search-icon
    :input-label="t('Search pages, projects and actions')"
    :placeholder="t('Search pages, projects and actions')"
    :empty-text="t('Nothing found')"
    :loading-text="t('Searching…')"
    :error-text="t('Search is not available, try again')"
    :move-hint="t('move')"
    :select-hint="t('open')"
    :close-hint="t('close')"
    :key-names="keyNames"
    :close-label="t('Close')"
    :close-on-select="false"
    @update:open="(v: boolean) => (shell.palette.value = v)"
    @select="open"
  >
    <template #item-trailing="{ item }">
      <ShellStatusLamp
        v-if="byKey.get(item.id)?.lamp"
        :state="byKey.get(item.id)!.lamp!"
        :label="byKey.get(item.id)!.lamp === 'published' ? t('Published') : t('Draft')"
      />
    </template>
  </GTCommandPalette>
</template>
