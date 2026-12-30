<script lang="ts">
import type { Filled, TypePreview } from '~/composables/useComponents'
import type { Reshaped } from '~/utils/componentDraft'

/** A saved field that keeps its values in another way, and what that does. */
export interface FieldChange extends Reshaped {
  preview: TypePreview
  /** The settings that do not apply to the new type, as they are called. */
  dropped: string[]
}
export type { Filled }
</script>

<script setup lang="ts">
// Asks before a save changes what documents hold (US-R219, US-R220, US-R228,
// US-R233): which values follow, which are removed and from where, and which
// documents get a new component. The numbers and rows are the API's, and
// confirming sends back what stands for exactly them.
import { GTAlert, GTButton, GTStack } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import ShellStatusLamp from '~/components/shell/StatusLamp.vue'
import type { DocumentRef, DroppedFrom, Part } from '~/composables/useComponents'
import type { ModelComponent } from '~/utils/components'
import { typeLabels } from '~/utils/fieldOptions'
import { languageName } from '~/utils/media'
import { cityOf } from '~/utils/zonedTime'

const open = defineModel<boolean>('open', { required: true })
const props = defineProps<{
  changes: FieldChange[]
  /** Fields that give documents a component; asked about on their own. */
  fills: Filled[]
  components: Pick<ModelComponent, 'name' | 'kind'>[]
  /** The main language of the content. */
  main: string
  /** Something else to know before the same save. */
  also?: string
  /** The documents are others than the ones confirmed a moment ago. */
  again?: boolean
  loading?: boolean
  /** More rows are on their way. */
  reading?: boolean
}>()
const emit = defineEmits<{ confirm: []; more: [field: string] }>()
const { t, locale } = useT()

const labels = computed(() => typeLabels(t))
const language = (l: string) => languageName(l, locale.value)
const sum = (of: (c: FieldChange) => number) => props.changes.reduce((n, c) => n + of(c), 0)
const lost = computed(() => sum((c) => c.preview.lost))

const retyped = (c: FieldChange) => c.from.type !== c.to.type
const joinsLanguages = (c: FieldChange) => !!c.from.i18n && !c.to.i18n
const onlyJoins = (c: FieldChange) => !retyped(c) && joinsLanguages(c)

const title = computed(() => {
  if (props.fills.length) {
    const field = props.fills.map((f) => f.field).join(', ')
    const n = Math.max(...props.fills.map((f) => f.documents))
    return n === 1 ? t('Add {field} to 1 document?', { field }) : t('Add {field} to {n} documents?', { field, n })
  }
  const [c] = props.changes
  if (!c || props.changes.length > 1) return t('Change {n} fields?', { n: props.changes.length })
  if (onlyJoins(c)) return t('One value for all languages?')
  return retyped(c) ? t('Change {field} to {type}?', { field: c.from.name, type: labels.value[c.to.type] }) : t('Change {field}?', { field: c.from.name })
})
const confirmLabel = computed(() => {
  if (props.fills.length) {
    const n = Math.max(...props.fills.map((f) => f.documents))
    return n === 1 ? t('Add to 1 document and save') : t('Add to {n} documents and save', { n })
  }
  if (lost.value) {
    if (props.changes.some((c) => partly(c))) return t('Remove what does not fit and save')
    return lost.value === 1 ? t('Remove 1 value and save') : t('Remove {n} values and save', { n: lost.value })
  }
  return props.changes.every(retyped) ? t('Change the type and save') : t('Save')
})

// --- how many ---------------------------------------------------------------------
/** Whether something stays of a value that does not fit. The languages that go
 *  are values of their own. */
const partly = (c: FieldChange) => !onlyJoins(c) && !!c.preview.dropped?.first.some((d) => d.kept.length)
const shownFirst = (c: FieldChange) => (c.preview.live && c.preview.dropped!.places > c.preview.dropped!.first.length ? t(', and those are listed first') : '')
function live(n: number, all: number): string {
  if (!n) return t('None of them is live')
  if (all === 1) return t('It is live')
  return n === 1 ? t('1 of them is live') : t('{n} of them are live', { n })
}
interface Count {
  n: number
  says: string
  link?: DocumentRef
}
function countsOf(c: FieldChange): Count[] {
  const { values, convert, lost: gone, live: shown, languages = [] } = c.preview
  const rows: Count[] = []
  if (!onlyJoins(c)) {
    rows.push({ n: convert, says: t('of {n} values fit and are converted', { n: values }) })
    const what = partly(c)
      ? gone === 1 ? t('does not fit whole, and the rest of it is removed') : t('do not fit whole, and the rest of them is removed')
      : gone === 1 ? t('does not fit and is removed') : t('do not fit and are removed')
    rows.push({ n: gone, says: `${what}. ${live(shown, gone)}${shownFirst(c)}` })
  }
  if (!joinsLanguages(c)) return rows
  for (const l of languages.filter((x) => x.kept)) {
    const name = language(l.locale)
    if (l.locale === props.main) rows.push({ n: l.kept, says: l.kept === 1 ? t('document keeps the {language} value', { language: name }) : t('documents keep the {language} value', { language: name }) })
    else {
      const names = { language: name, main: language(props.main) }
      rows.push({ n: l.kept, says: l.kept === 1 ? t('keeps the {language} value, because {main} is empty:', names) : t('keep the {language} value, because {main} is empty. The first is', names), link: l.first })
    }
  }
  for (const l of languages.filter((x) => x.lost)) {
    const name = { language: language(l.locale) }
    rows.push({ n: l.lost, says: `${l.lost === 1 ? t('{language} value is removed', name) : t('{language} values are removed', name)}. ${live(l.live, l.lost)}` })
  }
  return rows
}

// --- what a value was and becomes ---------------------------------------------------
function words(p: Part): string {
  switch (p.kind) {
    case 'boolean':
      return p.text === 'true' ? t('Yes') : t('No')
    case 'file':
      return p.name || t('A file that is no longer in Media')
    case 'document':
      return p.name || t('A document that is gone')
    case 'items':
      return p.count === 1 ? t('1 entry') : t('{n} entries', { n: p.count ?? 0 })
    case 'formatting':
      return t('Formatting')
    default:
      return p.text ?? ''
  }
}
/** The address of the document, where in it the value is when that is not the
 *  field itself, and that it is in the bin. */
const whereOf = (c: FieldChange, d: DroppedFrom) =>
  [d.slug && `/${d.slug}`, d.path !== c.from.name && d.path, d.bin && t('in the bin')].filter(Boolean).join(' · ')
/** Pages have an editor to open; the settings of the site and the bin do not. */
const linkTo = (d: DocumentRef & { bin?: boolean }) =>
  !d.bin && props.components.find((x) => x.name === d.type)?.kind === 'content_type' ? `/${d.type}/${d.documentId}` : undefined

// --- what else it means -------------------------------------------------------------
/** What a change to or from a time does, and on which clock. */
function clockSays({ from, to, preview }: FieldChange): string {
  const city = cityOf(preview.timeZone || 'UTC')
  const timed = (f: Reshaped['to']) => f.type === 'datetime' || (f.type === 'date' && !!f.includeTime)
  if (to.type === 'date' && !timed(from) && timed(to)) return t('A day without a time gets 00:00, {city} time.', { city })
  if (to.type === 'date' && timed(from) && !timed(to)) return t('The day is the one in {city}.', { city })
  if (timed(from) && to.type !== 'date') return t('A time is written as it is stored, in UTC: 2027-01-31T18:30:00Z.')
  return ''
}
/** What the site gets from now on: the words that stand out, and the rest. */
function siteSays(c: FieldChange): [string, string] {
  if (onlyJoins(c)) return [t('The site gets the one value at once'), t(', in every language, also on live pages.')]
  if (!retyped(c) && !!c.from.multiple !== !!c.to.multiple) {
    return c.to.multiple
      ? [t('The site gets a list instead of one value'), t(', at once and also on live pages. Change the code that reads')]
      : [t('The site gets one value instead of a list'), t(', at once and also on live pages. Change the code that reads')]
  }
  return c.preview.lost || !retyped(c)
    ? [t('The site gets the new values at once'), t(', also on live pages. Change the code that reads')]
    : [t('The site gets the new type at once'), t('. Change the code that reads')]
}
const mustFill = (f: Filled) => (f.missing ?? []).map((p) => ({ field: p.field, required: p.rule === 'required' }))
</script>

<template>
  <ConfirmDialog
    action="change_fields"
    v-model:open="open"
    :title="title"
    :confirm-label="confirmLabel"
    :cancel-label="t('Cancel')"
    :destructive="lost > 0"
    :loading="loading"
    initial-focus=".gt-modal__footer button"
    @confirm="emit('confirm')"
  >
    <GTStack class="fc">
      <GTAlert v-if="again" variant="warning" role="alert">{{ t('A document was saved in the meantime, so the numbers are others now. Nothing is saved yet.') }}</GTAlert>

      <section v-for="f in fills" :key="f.field" class="fc__field">
        <ul class="fc__counts">
          <li>
            <b class="fc__n">{{ f.documents }}</b>
            <span>{{ f.documents === 1 ? t('document gets one') : t('documents each get one') }} <code>{{ f.component }}</code>{{ t(', filled in with its default values') }}</span>
          </li>
          <li v-if="f.live">
            <b class="fc__n">{{ f.live }}</b>
            <span>{{ f.live === 1 ? t('of them is live, and the site gets the new field on it at once') : t('of them are live, and the site gets the new field on them at once') }}</span>
          </li>
        </ul>
        <GTAlert v-if="mustFill(f).length" variant="warning">
          <template v-for="m in mustFill(f)" :key="m.field"><code>{{ m.field }}</code> {{ t('in') }} <code>{{ f.component }}</code> {{ m.required ? t('is required and has no default.') : t('has a default that its own rules do not allow.') }}{{ ' ' }}</template>
          {{ t('Live pages stay up, but') }} <b>{{ f.documents === 1 ? t('the document cannot be published again') : t('none of the {n} can be published again', { n: f.documents }) }}</b> {{ t('until it is filled in.') }}
        </GTAlert>
      </section>
      <p v-if="fills.length">{{ t('New documents get one too.') }}</p>

      <section v-for="c in changes" :key="c.from.name" class="fc__field">
        <h3 v-if="changes.length > 1" class="fc__name">{{ retyped(c) ? t('{field} to {type}', { field: c.from.name, type: labels[c.to.type] }) : c.from.name }}</h3>
        <p v-if="c.preview.values && !c.preview.lost && !onlyJoins(c)">
          {{ c.preview.values === 1 ? t('The 1 value fits, so nothing is lost.') : t('All {n} values fit, so nothing is lost.', { n: c.preview.values }) }}
          {{ !retyped(c) && c.to.multiple && !c.from.multiple ? t('Each becomes a list with its value first.') : '' }}
        </p>
        <ul v-else-if="c.preview.values" class="fc__counts">
          <li v-for="(r, i) in countsOf(c)" :key="i">
            <b class="fc__n">{{ r.n }}</b>
            <span>{{ r.says }}{{ ' ' }}<template v-if="r.link"><NuxtLink v-if="linkTo(r.link)" :to="linkTo(r.link)" target="_blank">{{ r.link.title }}</NuxtLink><template v-else>{{ r.link.title }}</template></template></span>
          </li>
        </ul>
        <p v-if="c.preview.values && clockSays(c)">{{ clockSays(c) }}</p>

        <template v-if="c.preview.dropped">
          <ul class="fc__list" tabindex="0" :aria-label="changes.length > 1 ? t('Values that are removed from {field}', { field: c.from.name }) : t('Values that are removed')">
            <li v-for="(d, i) in c.preview.dropped.first" :key="i">
              <span class="fc__head">
                <NuxtLink v-if="linkTo(d)" :to="linkTo(d)" target="_blank" class="fc__title">{{ d.title }}</NuxtLink>
                <strong v-else class="fc__title">{{ d.title }}</strong>
                <ShellStatusLamp :state="d.published ? 'published' : 'draft'" :label="d.published ? t('Live') : t('Draft')" show-label />
              </span>
              <span v-if="whereOf(c, d)" class="fc__line fc__muted">{{ whereOf(c, d) }}</span>
              <span v-for="(p, k) in d.kept" :key="`kept ${k}`" class="fc__line">{{ p.locale ? `${language(p.locale)}: ` : '' }}{{ words(p) }} <span class="fc__muted">{{ t('stays') }}</span></span>
              <span v-for="(p, k) in d.lost" :key="`lost ${k}`" class="fc__line">{{ p.locale ? `${language(p.locale)}: ` : '' }}<del>{{ words(p) }}</del> <span class="fc__muted">{{ t('is removed') }}</span></span>
              <span v-if="d.more" class="fc__line fc__muted">{{ t('and {n} more', { n: d.more }) }}</span>
            </li>
          </ul>
          <p v-if="c.preview.dropped.places > c.preview.dropped.first.length" class="fc__more">
            <span role="status">{{ t('Showing {n} of {all}', { n: c.preview.dropped.first.length, all: c.preview.dropped.places }) }}</span>
            <GTButton variant="link" size="sm" :disabled="reading" @click="emit('more', c.from.name)">{{ t('Show {n} more', { n: Math.min(50, c.preview.dropped.places - c.preview.dropped.first.length) }) }}</GTButton>
          </p>
        </template>

        <p v-if="c.dropped.length">{{ t('These settings do not apply to the new type and are removed: {settings}', { settings: c.dropped.join(', ') }) }}</p>
        <GTAlert v-if="c.preview.values" :variant="c.preview.lost || onlyJoins(c) ? 'warning' : 'info'">
          <b>{{ siteSays(c)[0] }}</b>{{ siteSays(c)[1] }}<template v-if="!onlyJoins(c)">{{ ' ' }}<code>{{ c.to.name }}</code>{{ t(' as well.') }}</template>
        </GTAlert>
        <p v-if="c.preview.dropped?.files">{{ t('The files stay in Media.') }}</p>
      </section>
      <p v-if="lost">{{ t('History keeps the old versions, so a removed value can still be read there.') }}</p>
      <p v-if="also">{{ also }}</p>
    </GTStack>
  </ConfirmDialog>
</template>

<style scoped>
.fc p,
.fc__name {
  margin: 0;
}
.fc__field {
  display: grid;
  gap: var(--space-sm, 12px);
}
.fc__name {
  font-size: 1rem;
  overflow-wrap: anywhere;
}
.fc__counts,
.fc__list {
  display: grid;
  gap: 6px;
  margin: 0;
  padding: 0;
  overflow-wrap: anywhere;
  list-style: none;
}
.fc__counts li {
  display: grid;
  grid-template-columns: 44px minmax(0, 1fr);
  gap: 10px;
  align-items: baseline;
}
.fc__n {
  font-size: 20px;
  text-align: right;
}
.fc__list {
  max-height: 240px;
  overflow: auto;
  border: 1px solid var(--rz-border);
  border-radius: var(--rz-radius-sm);
  gap: 0;
}
.fc__list li {
  padding: 8px 12px;
}
.fc__list li + li {
  border-top: 1px solid var(--rz-border);
}
.fc__list:focus-visible {
  outline: 2px solid var(--rz-focus);
  outline-offset: 1px;
}
.fc__head {
  display: flex;
  gap: 12px;
  align-items: baseline;
  justify-content: space-between;
}
.fc__title {
  color: var(--rz-text);
  font-weight: 600;
}
.fc a {
  text-decoration: underline;
}
.fc__line {
  display: block;
}
.fc__line del {
  color: var(--rz-danger);
}
.fc__muted {
  color: var(--rz-text-muted);
}
.fc__more {
  display: flex;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
}
</style>
