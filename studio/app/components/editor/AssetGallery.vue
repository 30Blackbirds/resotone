<script setup lang="ts">
// An asset field that takes several files (US-R228, US-R290): the files in
// order, dragged by the grip or moved from the row's menu, and Add files, which
// picks several in one visit to the library. A field with a fewest or a most says
// how many there are. Files can be added and taken away past either: it can be
// saved, and blocks publishing.
import { GTButton, GTOverflowMenu, GTSortableList, type OverflowMenuItem } from '@grundtone/vue'
import AltPrompt from '~/components/editor/AltPrompt.vue'
import AssetCard from '~/components/editor/AssetCard.vue'
import { assetIdOf, countOf } from '~/utils/editor/assetValue'
import { rowsOf } from '~/utils/editor/rowKeys'
import { movedText, moveItems } from '~/utils/grundtoneTexts'
import type { FileKind, MediaAsset } from '~/utils/media'
import { track } from '~/utils/telemetry'

const props = defineProps<{ modelValue: unknown; name: string; requireAlt?: boolean; kinds?: FileKind[]; fewest?: number; most?: number }>()
const emit = defineEmits<{ 'update:modelValue': [unknown[]] }>()

const { t } = useT()
const overlay = useMediaOverlay()
const prompt = useTemplateRef<InstanceType<typeof AltPrompt>>('prompt')
const list = useTemplateRef<{ move: (from: number, to: number) => void }>('list')

const values = computed<unknown[]>(() => (Array.isArray(props.modelValue) ? props.modelValue : []))
const rows = computed(() => rowsOf(values.value, assetIdOf))
const count = computed(() => countOf(values.value, props.fewest, props.most))
const countId = useId()
const countSays = computed(() => {
  if (!count.value) return ''
  const { n, fewest, most, missing, over } = count.value
  const limit = most === undefined ? t('at least {n}', { n: fewest }) : !fewest ? t('at most {n}', { n: most }) : fewest === most ? t('exactly {n}', { n: most }) : t('{min} to {max}', { min: fewest, max: most })
  if (missing) return t('Files: {n} ({limit}), {missing} missing', { n, limit, missing })
  return over ? t('Files: {n} ({limit}), {over} too many', { n, limit, over }) : t('Files: {n} ({limit})', { n, limit })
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
    <p v-if="countSays" :id="countId" class="rz-field__hint ag__count" :class="{ 'ag__count--over': count?.over }" role="status">{{ countSays }}</p>
    <GTButton size="sm" variant="secondary" :aria-describedby="countSays ? countId : undefined" @click="add">{{ t('Add files') }}</GTButton>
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
.ag__count {
  margin: 0;
  font-variant-numeric: tabular-nums;
}
.ag__count--over {
  color: var(--rz-danger);
  font-weight: 600;
}
.ag__empty {
  color: var(--rz-text-muted);
}
</style>
