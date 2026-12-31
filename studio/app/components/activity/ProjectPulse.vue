<script setup lang="ts">
// Activity > Published and This project (US-R345): how often something was
// published in four weeks, and how much there is of each thing. Each number
// leads to its place, when the role may open it.
import { GTAlert, GTBarChart, GTSkeleton } from '@grundtone/vue'
import type { RouteLocationRaw } from 'vue-router'
import { pickLanguage } from '~/i18n/languages'
import { opens, type ActivitySummary } from '~/utils/activity/project'

const { t, locale } = useT()
const ws = useWorkspace()
const { editor } = useResonans()
const summary = ref<ActivitySummary | null>(null)
const failed = ref(false)
onMounted(async () => {
  try {
    summary.value = await editor.activitySummary()
    track('activity.summary.viewed')
  } catch {
    failed.value = true
  }
})

const language = computed(() => {
  const { code, format } = pickLanguage(locale.value)
  return format ?? code
})
const bars = computed(() => {
  const days = summary.value?.publishes.days ?? []
  // A date of the project's calendar, and no moment: read and written in UTC.
  const written = new Intl.DateTimeFormat(language.value, { timeZone: 'UTC', day: 'numeric', month: 'long' })
  return days.map((d, i) => ({
    label: written.format(new Date(d.date)),
    value: d.count,
    tick: i === 0 ? t('4 weeks ago') : i === days.length - 1 ? t('today') : undefined,
  }))
})
/** Nothing is said against four weeks with none, or that are not kept. */
const compared = computed(() => {
  const { total = 0, before } = summary.value?.publishes ?? {}
  if (!before) return ''
  if (total === before) return t('as many as the 4 weeks before')
  return total > before ? t('{n} more than the 4 weeks before', { n: total - before }) : t('{n} fewer than the 4 weeks before', { n: before - total })
})
const said = computed(() => [summary.value?.publishes.total === 1 ? t('publish in 4 weeks') : t('publishes in 4 weeks'), compared.value].filter(Boolean).join(', '))

const counts = computed<{ label: string; n: number; to?: RouteLocationRaw }[]>(() => {
  const c = summary.value?.counts
  if (!c) return []
  return [
    { label: t('Documents'), n: c.documents, to: '/content' },
    { label: t('Media'), n: c.media, to: { query: { overlay: 'media' } } },
    { label: t('Components'), n: c.components, to: { query: { overlay: 'components' } } },
    { label: t('Lists'), n: c.lists, to: { query: { overlay: 'lists' } } },
    { label: t('Members'), n: c.members, to: opens('members', ws.role.value) ? { query: { overlay: 'settings', tab: 'members' } } : undefined },
  ]
})
</script>

<template>
  <div class="pp">
    <GTAlert v-if="failed" variant="error" role="alert">{{ t('Could not load the numbers of the project') }}</GTAlert>
    <template v-else>
      <section aria-labelledby="activity-published">
        <h3 id="activity-published" class="ac-title">{{ t('Published') }}</h3>
        <div class="ac-box pp__published">
          <GTSkeleton v-if="!summary" shape="block" height="120px" />
          <template v-else>
            <p class="pp__said"><strong>{{ summary.publishes.total }}</strong> <span>{{ said }}</span></p>
            <GTBarChart
              class="pp__chart"
              :items="bars"
              :label="t('Publishes per day')"
              :marked="bars.length - 1"
              :axis="false"
              :height="56"
              :locale="language"
              :empty-text="t('No publishes yet')"
              :label-header="t('Day')"
              :value-header="t('Publishes')"
            />
          </template>
        </div>
      </section>
      <section aria-labelledby="activity-project">
        <h3 id="activity-project" class="ac-title">{{ t('This project') }}</h3>
        <div v-if="!summary" class="ac-box pp__published"><GTSkeleton shape="block" height="160px" /></div>
        <ul v-else class="ac-box pp__counts">
          <li v-for="c in counts" :key="c.label">
            <NuxtLink v-if="c.to" :to="c.to" class="pp__count"><span>{{ c.label }}</span> <span>{{ c.n.toLocaleString(language) }}</span></NuxtLink>
            <span v-else class="pp__count"><span>{{ c.label }}</span> <span>{{ c.n.toLocaleString(language) }}</span></span>
          </li>
        </ul>
      </section>
    </template>
  </div>
</template>

<style scoped>
.pp { display: grid; gap: 24px; }
.pp__published { padding: 16px; }
.pp__said { display: flex; align-items: baseline; gap: 8px; margin: 0 0 12px; color: var(--rz-text-muted); }
.pp__said strong { font-size: 22px; font-weight: 500; line-height: 28px; color: var(--rz-text); font-variant-numeric: tabular-nums; }
.pp__chart { --gt-bar-chart-marked: var(--rz-selection); }
.pp__counts { list-style: none; margin: 0; padding: 0; }
.pp__counts li { margin: 0; }
.pp__counts li + li { border-top: 1px solid var(--rz-border); }
.pp__count { display: flex; justify-content: space-between; gap: 16px; padding: 0 16px; line-height: 40px; color: inherit; text-decoration: none; font-variant-numeric: tabular-nums; }
a.pp__count:hover { background: var(--rz-bg-subtle); }
a.pp__count:focus-visible { outline-offset: -2px; }
</style>
