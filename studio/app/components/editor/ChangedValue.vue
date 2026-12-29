<script setup lang="ts">
// What one field was and is (US-R168): word by word for a text, side by side
// for files, and in words for everything else.
import { GTIcon } from '@grundtone/vue'
import ChangedText from '~/components/editor/ChangedText.vue'
import type { useNames } from '~/composables/useNames'
import type { Row } from '~/utils/editor/compare'
import { compareRichText, compareWords, type Line, type Part } from '~/utils/editor/textChanges'
import { settingWords, wordsFor } from '~/utils/editor/valueWords'

const props = defineProps<{ row: Row; names: ReturnType<typeof useNames> }>()
const { t } = useT()
const words = computed(() => wordsFor(t, props.names.names))

const isFiles = computed(() => props.row.field.type === 'asset')
const pictures = computed(() =>
  ([['before', props.row.before], ['now', props.row.now]] as const).flatMap(([when, ids]) =>
    (Array.isArray(ids) ? (ids as string[]) : []).map((id) => {
      const name = props.names.names.file(id) || '…'
      return { key: `${when} ${id}`, src: props.names.picture(id), caption: when === 'before' ? t('Before: {name}', { name }) : t('Now: {name}', { name }) }
    }),
  ),
)

const lines = computed<Line[]>(() => {
  const { field, before, now } = props.row
  if (field.type === 'richtext') return compareRichText(before, now, words.value.objectName)
  // '…' while a name is on its way.
  const [was, is] = [before, now].map((v) => (v === undefined || v === null || v === '' ? '' : words.value.valueWords(field, v) || '…')) as [string, string]
  if (field.type === 'string' || field.type === 'text') return [{ parts: compareWords(was, is) }]
  return [{ parts: [{ kind: 'removed', text: was }, { kind: 'added', text: is }].filter((p) => p.text) as Part[] }]
})
</script>

<template>
  <div v-if="isFiles" class="cv__files">
    <figure v-for="p in pictures" :key="p.key">
      <img v-if="p.src" :src="p.src" alt="" />
      <span v-else class="cv__none"><GTIcon name="file" size="md" /></span>
      <figcaption>{{ p.caption }}</figcaption>
    </figure>
  </div>
  <div v-else class="cv__lines">
    <p v-for="(l, i) in lines" :key="i">
      <ChangedText :parts="l.parts" :link-words="words.linkWords" />
      <span v-if="l.set" class="cv__set">{{ t('Was {before}, is now {now}', { before: settingWords(t, l.set.before), now: settingWords(t, l.set.now) }) }}</span>
    </p>
  </div>
</template>

<style scoped>
.cv__lines p { margin: 0; }
.cv__lines p + p { margin-top: 8px; }
.cv__set { display: block; color: var(--rz-text-muted); font-size: 13px; }
.cv__files { display: flex; flex-wrap: wrap; gap: 16px; }
.cv__files figure { margin: 0; width: 152px; }
.cv__files img, .cv__none { display: flex; align-items: center; justify-content: center; width: 152px; height: 84px; object-fit: cover; border: 1px solid var(--rz-border); border-radius: 5px; background: var(--rz-surface-2); }
.cv__files figcaption { margin-top: 4px; font-size: 13px; color: var(--rz-text-muted); overflow-wrap: anywhere; }
</style>
