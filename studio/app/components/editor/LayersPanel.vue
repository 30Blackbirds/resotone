<script setup lang="ts">
// Layers (US-R112): the document and its components as a tree, with the one
// selection of the editor. GTTreeView has the roles and the keys: arrows move,
// Enter selects.
import { GTTreeView, type TreeId, type TreeNode } from '@grundtone/vue'
import type { ComponentEditor } from '~/composables/useComponentEditor'

const props = defineProps<{ editor: ComponentEditor; type: string; title: string }>()
const { t } = useT()

/** The document's own row. A component's id is its key, which is never this. */
const DOCUMENT = '/'

const items = computed<TreeNode[]>(() => {
  const root: TreeNode = { id: DOCUMENT, label: `${props.type} · ${props.title}`, icon: 'file' }
  const rows = new Map([[DOCUMENT, root]])
  for (const { key, component, parent } of props.editor.places.value) {
    const row: TreeNode = { id: key, label: props.editor.line(component), icon: 'box' }
    rows.set(key, row)
    ;(rows.get(parent?.key ?? DOCUMENT)!.children ??= []).push(row)
  }
  return [root]
})

// Everything is open until it is closed; what is selected elsewhere is shown.
const closed = ref(new Set<string>())
const open = computed(() => [DOCUMENT, ...props.editor.places.value.map((p) => p.key)].filter((id) => !closed.value.has(id)))
watch(
  () => props.editor.trail.value.slice(0, -1).map((p) => p.key),
  (around) => {
    if (around.length) closed.value = new Set([...closed.value].filter((id) => id !== DOCUMENT && !around.includes(id)))
  },
)

// Pressing a row of GTTreeView both selects it and opens or closes it. Only the
// arrow at its left closes one here, so choosing a grid does not hide its cards.
let choosing = false
function choose(node: TreeNode) {
  choosing = true
  void nextTick(() => (choosing = false))
  props.editor.select(node.id === DOCUMENT ? '' : String(node.id))
}
function setOpen(ids: TreeId[] | Set<TreeId>) {
  const now = new Set([...ids].map(String))
  if (choosing && now.size < open.value.length) return
  closed.value = new Set(open.value.concat([...closed.value]).filter((id) => !now.has(id)))
}
</script>

<template>
  <section class="lp" :aria-label="t('Layers')">
    <h2 class="lp__title">{{ t('Layers') }}</h2>
    <GTTreeView
      :items="items"
      :label="t('Layers')"
      :selected="editor.selectedKey.value || DOCUMENT"
      :expanded="open"
      @select="choose"
      @update:expanded="setOpen"
    />
  </section>
</template>

<style scoped>
.lp__title {
  margin: 0 0 12px;
  font-size: 18px;
  font-weight: 600;
}
</style>
