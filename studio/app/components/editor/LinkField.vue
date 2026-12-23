<script setup lang="ts">
// A Link field (US-R234): what it links to, among the kinds the field allows,
// and whether it opens in a new tab. Stored as {kind, target, newTab}.
import EditorAssetPicker from '~/components/editor/AssetPicker.vue'
import type { Field } from '~/composables/useResonans'
import { DEFAULT_LINK_KINDS, linkKinds } from '~/utils/fieldOptions'
import type { TreeItem } from '~/utils/editor/types'

interface Link {
  kind: string
  target: string
  newTab?: boolean
}

const props = defineProps<{ field: Field; name: string; modelValue: unknown }>()
const emit = defineEmits<{ 'update:modelValue': [Link | undefined] }>()

const { t } = useT()
const { editor } = useResonans()

const stored = computed(() => props.modelValue as Partial<Link> | null | undefined)
const kinds = computed(() => {
  const allowed = props.field.linkKinds?.length ? props.field.linkKinds : DEFAULT_LINK_KINDS
  // A stored kind the field no longer allows is shown until it is changed.
  return linkKinds(t).filter((k) => allowed.includes(k.value) || k.value === stored.value?.kind)
})
const link = computed<Link>(() => {
  const v = stored.value
  return { kind: v?.kind || kinds.value[0]?.value || 'url', target: v?.target ?? '', newTab: v?.newTab }
})

const pages = ref<TreeItem[]>([])
watch(
  () => link.value.kind,
  async (kind) => {
    if (kind === 'page' && !pages.value.length) pages.value = await editor.tree().catch(() => [])
  },
  { immediate: true },
)

function change(part: Partial<Link>) {
  const next = { ...link.value, ...part }
  if (!next.newTab) delete next.newTab
  emit('update:modelValue', next)
}
</script>

<template>
  <div class="lf">
    <select
      v-if="kinds.length > 1"
      class="rz-input"
      :aria-label="`${name}: ${t('Links to')}`"
      :value="link.kind"
      @change="change({ kind: ($event.target as HTMLSelectElement).value, target: '' })"
    >
      <option v-for="k in kinds" :key="k.value" :value="k.value">{{ k.label }}</option>
    </select>
    <select v-if="link.kind === 'page'" class="rz-input" :aria-label="name" :value="link.target" @change="change({ target: ($event.target as HTMLSelectElement).value })">
      <option value="">{{ t('Choose a page') }}</option>
      <option v-for="p in pages" :key="p.id" :value="p.id">{{ p.title || p.slug }}</option>
    </select>
    <EditorAssetPicker v-else-if="link.kind === 'asset'" :model-value="link.target" @update:model-value="(id: string) => change({ target: id })" />
    <input
      v-else
      class="rz-input"
      :type="link.kind === 'email' ? 'email' : 'url'"
      :aria-label="name"
      :placeholder="link.kind === 'email' ? '' : 'https://'"
      :value="link.target"
      @input="change({ target: ($event.target as HTMLInputElement).value })"
    />
    <label v-if="field.newTab" class="lf__tab">
      <input type="checkbox" :checked="!!link.newTab" @change="change({ newTab: ($event.target as HTMLInputElement).checked })" />
      {{ t('Open in a new tab') }}
    </label>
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
</style>
