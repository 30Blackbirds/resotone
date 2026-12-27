<script setup lang="ts">
// An asset field that takes several files (US-R228, US-R290): the files in
// order, dragged by the grip or moved from the row's menu, and Add files, which
// picks several in one visit to the library.
import { GTButton, GTOverflowMenu, GTSortableList, type OverflowMenuItem } from '@grundtone/vue'
import AltPrompt from '~/components/editor/AltPrompt.vue'
import AssetCard from '~/components/editor/AssetCard.vue'
import { assetIdOf } from '~/utils/editor/assetValue'
import { movedText, moveItems } from '~/utils/grundtoneTexts'
import type { FileKind, MediaAsset } from '~/utils/media'
import { track } from '~/utils/telemetry'

const props = defineProps<{ modelValue: unknown; name: string; requireAlt?: boolean; kinds?: FileKind[] }>()
const emit = defineEmits<{ 'update:modelValue': [unknown[]] }>()

const { t } = useT()
const overlay = useMediaOverlay()
const prompt = useTemplateRef<InstanceType<typeof AltPrompt>>('prompt')
const list = useTemplateRef<{ move: (from: number, to: number) => void }>('list')

const values = computed<unknown[]>(() => (Array.isArray(props.modelValue) ? props.modelValue : []))
/** Each file once in the list has its id as key; one that is there again has a number too. */
const rows = computed(() => {
  const seen = new Map<string, number>()
  return values.value.map((value) => {
    const id = assetIdOf(value)
    const n = seen.get(id) ?? 0
    seen.set(id, n + 1)
    return { key: `${id}:${n}`, id, value }
  })
})
const known = reactive(new Map<string, MediaAsset>())
const nameOf = (id: string) => known.get(id)?.filename ?? id

async function add() {
  const picked = await overlay.open({ kinds: props.kinds, multiple: true, startUpload: !values.value.length })
  const files = await prompt.value!.accept(picked ?? [], !!props.requireAlt)
  if (!files.length) return
  track('editor.asset_picked', { files: files.length })
  for (const a of files) known.set(a.id, a)
  emit('update:modelValue', [...values.value, ...files.map((a) => a.id)])
}
const setAt = (i: number, v: unknown) => emit('update:modelValue', values.value.map((x, j) => (j === i ? v : x)))
function onMenu(i: number, item: OverflowMenuItem) {
  if (item.value === 'remove') emit('update:modelValue', values.value.filter((_, j) => j !== i))
  else list.value?.move(i, item.value === 'up' ? i - 1 : i + 1)
}
</script>

<template>
  <div class="ag">
    <GTSortableList
      v-if="rows.length"
      ref="list"
      :items="rows"
      item-key="key"
      :item-text="(row) => nameOf(row.id)"
      hide-moves
      arrow-keys
      :aria-label="name"
      :handle-label="t('Drag, or use the arrow keys')"
      :announce="movedText(t)"
      @reorder="({ items }) => emit('update:modelValue', items.map((row) => row.value))"
    >
      <template #item="{ item, index }">
        <AssetCard :value="item.value" :asset="known.get(item.id)" @loaded="(a: MediaAsset) => known.set(a.id, a)" @update:value="setAt(index, $event)" />
      </template>
      <template #actions="{ item, index }">
        <GTOverflowMenu
          :items="[...moveItems(t, index, rows.length), { label: t('Remove'), value: 'remove', danger: true }]"
          :aria-label="t('Actions for {name}', { name: nameOf(item.id) })"
          @select="onMenu(index, $event)"
        />
      </template>
    </GTSortableList>
    <span v-else class="ag__empty">{{ t('No file chosen') }}</span>
    <GTButton size="sm" variant="secondary" @click="add">{{ t('Add files') }}</GTButton>
    <AltPrompt ref="prompt" />
  </div>
</template>

<style scoped>
.ag {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 8px;
}
.ag > :first-child:not(.ag__empty) {
  width: 100%;
}
.ag__empty {
  color: var(--rz-text-muted);
}
</style>
