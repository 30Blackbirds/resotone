<script setup lang="ts">
// Activity > Usage (US-R347): what the project uses on this installation, in a
// month or a year. Three figures, and a chart of the one that is chosen.
import { downloadBlob } from '@grundtone/utils'
import { GTAlert, GTBarChart, GTButton, GTIcon, GTSelect, GTSkeleton, useToast } from '@grundtone/vue'
import { pickLanguage } from '~/i18n/languages'
import { changeOf, chartOf, dayOf, figureOf, periodOf, USAGE_METRICS, type Usage, type UsageMetric, type UsagePeriod } from '~/utils/activity/usage'
import { errorText } from '~/utils/errorText'

const { t, locale } = useT()
const { editor } = useResonans()
const language = computed(() => {
  const { code, format } = pickLanguage(locale.value)
  return format ?? code
})

const period = ref<UsagePeriod>('this_month')
const periods = computed(() => [
  { value: 'this_month', label: t('This month') },
  { value: 'last_month', label: t('Last month') },
  { value: 'last_12_months', label: t('Last 12 months') },
])
const usage = ref<Usage | null>(null)
const failed = ref(false)
let latest = 0
async function read() {
  const mine = ++latest
  usage.value = null
  failed.value = false
  try {
    const found = await editor.usage(period.value)
    if (mine === latest) usage.value = found // and not a slow answer to an older question
  } catch {
    if (mine === latest) failed.value = true
  }
}
onMounted(() => {
  track('usage.viewed')
  void read()
})
watch(period, read)

const metric = ref<UsageMetric>('requests')
const names = computed<Record<UsageMetric, string>>(() => ({ requests: t('API requests'), traffic: t('Delivery traffic'), storage: t('Media storage') }))
const tiles = computed(() =>
  USAGE_METRICS.map((id) => {
    const u = usage.value
    const total = u?.[id].total ?? null
    return { id, name: names.value[id], figure: total === null ? '–' : figureOf(language.value, id, total), change: u ? changeOf(t, language.value, id, u) : '' }
  }),
)
const title = computed(() =>
  usage.value?.unit === 'month' ? t('{name} per month', { name: names.value[metric.value] }) : t('{name} per day', { name: names.value[metric.value] }),
)
const chart = computed(() => usage.value && chartOf(language.value, metric.value, usage.value))
/** Said for as long as there is something on the page that was not counted. */
const began = computed(() => {
  const u = usage.value
  return u && u.countedFrom > u.compared.from ? t('The counting began on {date}.', { date: dayOf(language.value, u.countedFrom) }) : ''
})

const toast = useToast()
const exporting = ref(false)
async function runExport() {
  exporting.value = true
  try {
    downloadBlob(await editor.exportUsage(period.value), 'usage.csv')
  } catch (e) {
    toast.error(`${t('Export failed')}. ${errorText(t, e)}`)
  } finally {
    exporting.value = false
  }
}
</script>

<template>
  <div class="pu">
    <div class="pu__top">
      <p class="pu__period" role="status">
        <template v-if="usage">{{ periodOf(t, language, usage) }}</template>
        <span v-else-if="!failed" class="rz-visually-hidden">{{ t('Loading…') }}</span>
      </p>
      <GTSelect v-model="period" size="sm" placeholder="" :aria-label="t('Period')" :options="periods" />
    </div>
    <GTAlert v-if="failed" variant="error" role="alert">
      {{ t('Could not load usage') }}
      <GTButton variant="link" size="sm" @click="read">{{ t('Try again') }}</GTButton>
    </GTAlert>
    <template v-else>
      <div class="pu__tiles">
        <button v-for="tile in tiles" :key="tile.id" type="button" class="pu__tile" :aria-pressed="tile.id === metric" @click="metric = tile.id">
          <span class="pu__name">{{ tile.name }}</span>
          <template v-if="usage"><span class="pu__figure">{{ tile.figure }}</span> <span class="pu__name">{{ tile.change }}</span></template>
          <GTSkeleton v-else shape="block" height="48px" />
        </button>
      </div>
      <section class="ac-box pu__chart" aria-labelledby="usage-chart">
        <div class="pu__head">
          <h3 id="usage-chart">{{ title }}</h3>
          <GTButton variant="outlined" size="sm" raised :loading="exporting" @click="runExport"><GTIcon name="download" size="sm" /> {{ t('Export') }}</GTButton>
        </div>
        <GTBarChart
          v-if="chart"
          class="pu__bars"
          v-bind="chart"
          :label="title"
          :height="200"
          :locale="language"
          :empty-text="chart.items.length ? t('Nothing used yet') : t('Not counted')"
          :label-header="usage?.unit === 'month' ? t('Month') : t('Day')"
          :value-header="names[metric]"
        />
        <GTSkeleton v-else shape="block" height="224px" />
      </section>
      <p class="pu__note">
        <GTIcon name="info-circle" size="sm" />
        <span>{{ t('Counted by this installation.') }} {{ began }} {{ t('Traffic is what Resotone sends itself. Files from a CDN or a file store are not in it.') }}</span>
      </p>
    </template>
  </div>
</template>

<style scoped>
.pu { display: grid; grid-template-columns: minmax(0, 1fr); gap: 16px; }
.pu p { margin: 0; }
.pu__top { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; }
.pu__period { color: var(--rz-text-muted); }
/* The name of a month begins with a small letter in many languages. */
.pu__period::first-letter { text-transform: uppercase; }
.pu__tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr)); gap: 16px; }
.pu__tile { display: grid; align-content: start; gap: 4px; padding: 16px; border: 1px solid var(--rz-border-strong); border-radius: 6px; background: var(--rz-surface); color: inherit; font: inherit; text-align: start; cursor: pointer; }
.pu__tile:hover { background: var(--rz-bg-subtle); }
.pu__tile[aria-pressed='true'] { border-color: var(--rz-ink); background: var(--rz-selection-soft); }
.pu__name { min-height: 18px; font-size: 12px; line-height: 18px; color: var(--rz-text-muted); }
.pu__figure { font-size: 22px; font-weight: 500; line-height: 28px; font-variant-numeric: tabular-nums; }
.pu__chart { padding: 16px; }
.pu__head { display: flex; align-items: center; justify-content: space-between; gap: 8px; margin-bottom: 16px; }
.pu__head h3 { margin: 0; font-size: 15px; font-weight: 600; line-height: 24px; }
.pu__bars { --gt-bar-chart-marked: var(--rz-selection); }
.pu__note { display: flex; gap: 8px; font-size: 12px; line-height: 18px; color: var(--rz-text-muted); }
.pu__note > :first-child { flex: none; }
</style>
