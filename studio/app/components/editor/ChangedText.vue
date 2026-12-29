<script setup lang="ts">
// A text with what was removed struck through and what was added underlined
// (US-R168). A screen reader hears which is which; it is never colour alone.
import type { Formatting, Part } from '~/utils/editor/textChanges'
import { formattingWords } from '~/utils/editor/valueWords'
import type { Obj } from '~/utils/richText/portableText'

const props = defineProps<{ parts: Part[]; linkWords?: (link: Obj) => string }>()
const { t } = useT()
const noteOf = (f: Formatting[]) => f.map((x) => formattingWords(t, x, props.linkWords ?? (() => ''))).join(', ')
</script>

<template>
  <span class="ct"><template v-for="(p, i) in parts" :key="i"><del v-if="p.kind === 'removed'"><span class="rz-visually-hidden">{{ t('removed') }}: </span>{{ p.text }}</del><ins v-else-if="p.kind === 'added'"><span class="rz-visually-hidden">{{ t('added') }}: </span>{{ p.text }}</ins><mark v-else-if="p.formatting">{{ p.text }}</mark><template v-else>{{ p.text }}</template><template v-if="p.kind === 'removed' && parts[i + 1]?.kind === 'added'">{{ ' ' }}</template><span v-if="p.formatting" class="ct__note">{{ ` (${noteOf(p.formatting)})` }}</span></template></span>
</template>

<style scoped>
.ct { white-space: pre-wrap; overflow-wrap: anywhere; }
ins, del, mark { border-radius: 3px; padding: 0 2px; color: inherit; -webkit-box-decoration-break: clone; box-decoration-break: clone; }
ins { background: color-mix(in srgb, var(--rz-success) 20%, transparent); text-decoration: underline; text-underline-offset: 3px; }
del { background: color-mix(in srgb, var(--rz-danger) 16%, transparent); text-decoration: line-through; }
/* The words are the same; what is said after them is new. */
mark { background: none; text-decoration: underline dotted; text-underline-offset: 3px; }
.ct__note { color: var(--rz-text-muted); font-size: 13px; }
</style>
