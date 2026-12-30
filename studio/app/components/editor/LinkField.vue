<script setup lang="ts">
// A Link field (US-R234): what it links to, among the kinds the field allows,
// and whether it opens in a new tab. Stored as {kind, target, newTab}.
import { GTButton } from '@grundtone/vue'
import AssetCard from '~/components/editor/AssetCard.vue'
import TargetPicker from '~/components/editor/TargetPicker.vue'
import TargetRow from '~/components/editor/TargetRow.vue'
import type { Field } from '~/composables/useResonans'
import { usePicking } from '~/composables/usePicking'
import { useTargets } from '~/composables/useTargets'
import { targetWords, type TargetWords } from '~/utils/editor/targets'
import { DEFAULT_LINK_KINDS } from '~/utils/fieldOptions'

interface Link {
  kind: string
  target: string
  newTab?: boolean
}

const props = defineProps<{ field: Field; name: string; modelValue: unknown; readonly?: boolean; /** Open the picker at once when there is no link. */ choosing?: boolean; /** What to do about a page that is gone, where that does not stop publishing. */ gone?: string }>()
const emit = defineEmits<{ 'update:modelValue': [Link | undefined] }>()

const { t } = useT()
const targets = useTargets()

const link = computed(() => props.modelValue as Partial<Link> | null | undefined)
const kinds = computed(() => (props.field.linkKinds?.length ? props.field.linkKinds : DEFAULT_LINK_KINDS))

/** The file that is not in Media any more. */
const lost = ref('')
const words = computed<TargetWords | null>(() => {
  const { kind, target } = link.value ?? {}
  if (!target) return null
  if (kind === 'page') {
    const said = targetWords(t, targets.get(target))
    return said.error && props.gone ? { ...said, error: props.gone } : said
  }
  if (kind !== 'asset') return { title: target, sub: kind === 'email' ? t('Email') : t('Web address') }
  if (lost.value !== target) return { title: t('File') }
  return { title: t('Deleted file'), sub: t('It is in the bin or gone'), error: t('Choose another file, or remove the link. The page cannot be published until then.') }
})

const root = useTemplateRef<HTMLElement>('root')
const { picking, close } = usePicking<true>(root)
/** The link as it was when the picker opened, to put back. */
let before: Link | undefined
let changed = false
function open() {
  before = props.modelValue as Link | undefined
  changed = false
  picking.value = true
}
if (props.choosing && !words.value) open()

// A new tab chosen while the field allowed it can still be turned off, and is
// dropped with the next change.
const asksNewTab = computed(() => props.field.newTab || !!link.value?.newTab)
function change(part: Partial<Link>) {
  const next = { kind: '', target: '', ...link.value, ...part }
  if (!next.newTab || !props.field.newTab) delete next.newTab
  emit('update:modelValue', next)
}
function choose(kind: string, target: string) {
  change({ kind, target })
  void close()
}
// An address is stored while it is written, so that a save takes it along.
function write(kind: string, target: string) {
  changed = true
  change({ kind, target })
}
function putBack() {
  if (changed) emit('update:modelValue', before)
  changed = false
}
function cancel() {
  putBack()
  void close()
}
function clear() {
  emit('update:modelValue', undefined)
  void close()
}
</script>

<template>
  <div ref="root" class="lf">
    <TargetPicker v-if="picking && !readonly" :kinds="kinds" :kind="link?.kind" :target="link?.target" :name="name" @choose="choose" @write="write" @put-back="putBack" @done="close()" @cancel="cancel" />
    <template v-else-if="words">
      <TargetRow :words="words" :name="name" :readonly="readonly" @change="open" @clear="clear">
        <AssetCard v-if="link!.kind === 'asset' && !words.error" class="lf__file" :value="link!.target" :disabled="readonly" @missing="lost = link!.target!" />
      </TargetRow>
      <label v-if="asksNewTab" class="lf__tab">
        <input type="checkbox" :checked="!!link!.newTab" @change="change({ newTab: ($event.target as HTMLInputElement).checked })" />
        {{ t('Open in a new tab') }}
      </label>
    </template>
    <span v-else-if="readonly" class="lf__none">{{ t('No link') }}</span>
    <GTButton type="button" v-else class="lf__add" size="sm" variant="secondary" data-choose :aria-label="`${name}: ${t('Choose a link')}`" @click="open">{{ t('Choose a link') }}</GTButton>
  </div>
</template>

<style scoped>
.lf {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.lf__tab {
  display: flex;
  gap: 8px;
  align-items: center;
}
.lf__file {
  flex: 1;
}
.lf__none {
  color: var(--rz-text-muted);
}
.lf__add {
  align-self: flex-start;
}
</style>
