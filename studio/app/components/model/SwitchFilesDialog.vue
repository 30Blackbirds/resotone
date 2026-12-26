<script lang="ts">
import type { TypePreview } from '~/composables/useComponents'

/** A saved field that switches between one file and several, and what that does
 *  to the values stored in it. */
export interface Switched {
  was: string
  several: boolean
  preview: TypePreview
}
</script>

<script setup lang="ts">
// Asks before a field takes several files, or one again (US-R228 AC-7): the
// site gets a list where it had one file, or the reverse, and with one file
// the others are taken out of the field. Those are shown, and confirming sends
// back what stands for exactly them.
import { GTAlert, GTConfirmDialog, GTStack } from '@grundtone/vue'
import type { Dropped, FileRef } from '~/composables/useComponents'

const open = defineModel<boolean>('open', { required: true })
const props = defineProps<{
  fields: Switched[]
  /** Something else to know before the same save. */
  also?: string
  /** The files are others than the ones confirmed a moment ago. */
  again?: boolean
  loading?: boolean
}>()
const emit = defineEmits<{ confirm: [confirmed: Record<string, string>] }>()
const { t } = useT()

const takesOut = computed(() => props.fields.some((f) => f.preview.dropped))
const nameOf = (f: FileRef) => f.name || t('A file that is no longer in Media')
const filesOf = (d: Dropped['first'][number]) => {
  const names = d.files.map(nameOf).join(', ')
  return d.more ? `${names} ${t('and {n} more', { n: d.more })}` : names
}
const whereOf = (d: Dropped['first'][number]) =>
  [d.path, d.published && t('published'), d.draft && t('draft'), d.bin && t('in the bin')].filter(Boolean).join(' · ')

function confirm() {
  emit('confirm', Object.fromEntries(props.fields.flatMap((f) => (f.preview.dropped ? [[f.was, f.preview.dropped.confirm]] : []))))
}
</script>

<template>
  <GTConfirmDialog
    v-model:open="open"
    :title="takesOut ? t('Take files out of the field?') : t('Change what the site gets?')"
    :confirm-label="takesOut ? t('Take them out and save') : t('Save')"
    :cancel-label="t('Cancel')"
    :destructive="takesOut"
    :loading="loading"
    @confirm="confirm"
  >
    <GTStack class="sf">
      <GTAlert v-if="again" variant="warning" role="alert">{{ t('A document was saved in the meantime, so the files are others now. Nothing is saved yet.') }}</GTAlert>
      <section v-for="f in fields" :key="f.was" class="sf__field">
        <h3 class="sf__name">{{ f.was }}</h3>
        <p>
          {{ f.several
            ? t('Stored values: {n}. Each becomes a list with its file first. No file is lost.', { n: f.preview.values })
            : t('Stored values: {n}. Each keeps its first file.', { n: f.preview.values }) }}
        </p>
        <template v-if="f.preview.dropped">
          <p>{{ t('Files taken out: {files}. Documents: {documents}. The files stay in Media.', { files: f.preview.dropped.files, documents: f.preview.dropped.documents }) }}</p>
          <ul class="sf__list" tabindex="0" :aria-label="t('Files taken out of {field}', { field: f.was })">
            <li v-for="(d, i) in f.preview.dropped.first" :key="i">
              <strong>{{ d.title }}</strong> <span class="sf__muted">{{ whereOf(d) }}</span>
              <span class="sf__line">{{ t('Keeps {file}', { file: nameOf(d.kept) }) }}</span>
              <span class="sf__line">{{ t('Takes out {files}', { files: filesOf(d) }) }}</span>
            </li>
            <li v-if="f.preview.dropped.places > f.preview.dropped.first.length" class="sf__muted">
              {{ t('and {n} more', { n: f.preview.dropped.places - f.preview.dropped.first.length }) }}
            </li>
          </ul>
        </template>
        <GTAlert variant="info">
          {{ f.several
            ? t('The site gets a list instead of one file as soon as you save. Change the code that reads {field} as well.', { field: f.was })
            : t('The site gets one file instead of a list as soon as you save. Change the code that reads {field} as well.', { field: f.was }) }}
        </GTAlert>
      </section>
      <p v-if="also">{{ also }}</p>
    </GTStack>
  </GTConfirmDialog>
</template>

<style scoped>
.sf p,
.sf__name {
  margin: 0;
}
.sf__field {
  display: grid;
  gap: var(--space-sm, 8px);
}
.sf__name {
  font-size: 1rem;
  overflow-wrap: anywhere;
}
.sf__list {
  display: grid;
  gap: var(--space-sm, 8px);
  max-height: 240px;
  margin: 0;
  padding: var(--space-sm, 8px);
  overflow: auto;
  overflow-wrap: anywhere;
  list-style: none;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
}
.sf__line {
  display: block;
}
.sf__muted {
  color: var(--rz-text-muted);
}
</style>
