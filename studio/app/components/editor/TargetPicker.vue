<script setup lang="ts">
// Where a new target is chosen (US-R235): a page is searched for, an address is
// written, a file is taken from Media. With more than one kind there is a tab
// for each. An address is told as it is written, so that a save takes it along;
// Cancel, Escape, an emptied box and another tab ask for what was there before.
import { GTButton, GTTabPanel, GTTabs } from '@grundtone/vue'
import AssetPicker from '~/components/editor/AssetPicker.vue'
import TargetSearch from '~/components/editor/TargetSearch.vue'
import { useTargets } from '~/composables/useTargets'
import type { TreeItem } from '~/utils/editor/types'
import { asAddress } from '~/utils/richText/portableText'

const props = defineProps<{
  /** The kinds of target to choose among, at least one. */
  kinds: string[]
  /** What is chosen now, to start from. */
  kind?: string
  target?: string
  /** The field's name: the picker is a group of its own under it. */
  name: string
  searchLabel?: string
  types?: string[]
  without?: string[]
  note?: string
}>()
const emit = defineEmits<{
  choose: [kind: string, target: string]
  /** An address as it is so far. */
  write: [kind: string, target: string]
  /** What is written is taken back. */
  putBack: []
  /** The address is as it should be. */
  done: []
  cancel: []
}>()

const { t } = useT()
const targets = useTargets()
const labels = computed<Record<string, string>>(() => ({ page: t('Page'), url: t('Web address'), email: t('Email'), asset: t('File') }))
const tab = ref(props.kind && props.kinds.includes(props.kind) ? props.kind : props.kinds[0]!)

const uid = useId()
const tabbed = computed(() => props.kinds.length > 1)
const tabs = computed(() => ({
  modelValue: `${uid}-${tab.value}`,
  tabs: props.kinds.map((k) => ({ id: `${uid}-${k}`, label: labels.value[k]! })),
  variant: 'segment' as const,
  ariaLabel: t('Links to'),
  'onUpdate:modelValue': (id: string) => show(id.slice(uid.length + 1)),
}))

interface Chosen {
  kind?: string
  target?: string
}
const now = (): Chosen => ({ kind: props.kind, target: props.target })
const same = (a: Chosen, b: Chosen) => a.kind === b.kind && (a.target ?? '') === (b.target ?? '')
const boxes = ({ kind, target = '' }: Chosen): Record<string, string> => ({ url: kind === 'url' ? target : '', email: kind === 'email' ? target : '' })

const before = now()
/** The text in each box, as it is typed: "example.com" stays that. */
const written = ref(boxes(before))
/** What the field has because of this picker. */
let told = before
function putBack() {
  told = before
  emit('putBack')
}
function write(kind: string, text: string) {
  written.value[kind] = text
  if (!text.trim()) return putBack()
  told = { kind, target: kind === 'url' ? asAddress(text) : text.trim() }
  emit('write', kind, told.target!)
}
function show(kind: string) {
  if (kind === tab.value) return
  if (!same(told, before)) putBack()
  written.value = boxes(before)
  tab.value = kind
}
// Changed by something else, as Undo does: the boxes follow.
watch(now, (chosen) => {
  if (same(chosen, told)) return
  told = chosen
  written.value = boxes(chosen)
})

function choose(item: TreeItem) {
  targets.keep(item)
  emit('choose', 'page', item.id)
}

const root = useTemplateRef<HTMLElement>('root')
onMounted(() => (root.value?.querySelector<HTMLElement>('input') ?? root.value?.querySelector<HTMLElement>('[role="tabpanel"] button, .ap button'))?.focus())
</script>

<template>
  <div ref="root" class="tp" role="group" :aria-label="name" @keydown.esc.prevent.stop="emit('cancel')">
    <component :is="tabbed ? GTTabs : 'div'" v-bind="tabbed ? tabs : {}">
      <component :is="tabbed ? GTTabPanel : 'div'" v-for="k in kinds" :id="tabbed ? `${uid}-${k}` : undefined" :key="k">
        <template v-if="k === 'page'">
          <TargetSearch :label="searchLabel ?? t('Search pages')" :types="types" :without="without" :note="note" @choose="choose" />
          <div class="tp__acts"><GTButton type="button" size="sm" variant="link" @click="emit('cancel')">{{ t('Cancel') }}</GTButton></div>
        </template>
        <template v-else-if="k === 'asset'">
          <AssetPicker model-value="" @update:model-value="(id: string) => emit('choose', 'asset', id)" />
          <div class="tp__acts"><GTButton type="button" size="sm" variant="link" @click="emit('cancel')">{{ t('Cancel') }}</GTButton></div>
        </template>
        <template v-else>
          <input
            :value="written[k]"
            class="rz-input"
            :type="k === 'email' ? 'email' : 'url'"
            :aria-label="labels[k]"
            :placeholder="k === 'email' ? '' : 'https://'"
            @input="write(k, ($event.target as HTMLInputElement).value)"
            @keydown.enter.prevent="written[k]?.trim() && emit('done')"
          />
          <div class="tp__acts">
            <GTButton type="button" size="sm" variant="outlined" @click="emit('cancel')">{{ t('Cancel') }}</GTButton>
            <GTButton type="button" size="sm" variant="primary" :disabled="!written[k]?.trim()" @click="emit('done')">{{ t('Use address') }}</GTButton>
          </div>
        </template>
      </component>
    </component>
  </div>
</template>

<style scoped>
.tp {
  padding: 12px;
  border: 1px solid var(--rz-ink);
  border-radius: var(--rz-radius);
  background: var(--rz-bg);
  box-shadow: 4px 4px 0 var(--shadow-hard-color);
}
.tp__acts {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 8px;
}
.tp :deep(.gt-tabs__list) {
  flex-wrap: wrap;
  padding: 2px;
  border: 1px solid var(--rz-border-strong);
  border-radius: var(--rz-radius);
  background: none;
}
.tp :deep(.gt-tabs__tab) {
  min-height: 28px;
  padding: 2px 6px;
}
.tp :deep(.gt-tabs__tab--active) {
  background: var(--rz-selection-soft);
  box-shadow: none;
}
/* The picker stands inside the editor's own tabs, whose line reaches these too. */
.tp :deep(.gt-tabs__tab--active)::after {
  content: none;
}
.tp :deep(.gt-tabs__panel) {
  padding-top: 8px;
}
</style>
