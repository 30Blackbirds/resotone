// What a project uses on this installation (US-R347): the server's answer, and
// how its figures are said. Dates are of a calendar, so they are read and
// written in UTC.
import { formatBytes } from '@grundtone/utils'
import type { Translate } from '~/utils/shell'

export const USAGE_PERIODS = ['this_month', 'last_month', 'last_12_months'] as const
export type UsagePeriod = (typeof USAGE_PERIODS)[number]
export const USAGE_METRICS = ['requests', 'traffic', 'storage'] as const
export type UsageMetric = (typeof USAGE_METRICS)[number]

/** null is not counted, which is not 0. */
interface Figure { total: number | null; before: number | null }
export interface Usage extends Record<UsageMetric, Figure> {
  period: UsagePeriod
  from: string
  to: string
  compared: { from: string; to: string }
  /** The first day that was counted. */
  countedFrom: string
  /** The files in Media now. */
  files: number
  unit: 'day' | 'month'
  values: ({ date: string } & Record<UsageMetric, number | null>)[]
}

const written = (language: string, options: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(language, { timeZone: 'UTC', ...options })

export const dayOf = (language: string, date: string) => written(language, { day: 'numeric', month: 'long', year: 'numeric' }).format(new Date(date))

/** Whether the period goes to today, so that its last value is still growing. */
const running = (u: Usage) => u.period !== 'last_month'

export function periodOf(t: Translate, language: string, u: Usage) {
  const period = written(language, { month: 'long', year: 'numeric' }).formatRange(new Date(u.from), new Date(u.to))
  return running(u) ? t('{period} so far', { period }) : period
}

export const figureOf = (language: string, metric: UsageMetric, n: number) => (metric === 'requests' ? n.toLocaleString(language) : formatBytes(n, language))

/** What is said under a figure: the change since the period before, when there
 *  was one, and for storage the number of files now. */
export function changeOf(t: Translate, language: string, metric: UsageMetric, u: Usage) {
  const { total, before } = u[metric]
  if (total === null) return t('Not counted')
  const than = u.unit === 'month' ? t('the 12 months before') : written(language, { month: 'long' }).format(new Date(u.compared.from))
  const versus = (change: string) => t('{change} vs {period}', { change, period: than })
  if (metric !== 'storage') {
    return before ? versus(new Intl.NumberFormat(language, { style: 'percent', maximumFractionDigits: 0, signDisplay: 'exceptZero' }).format(total / before - 1)) : ''
  }
  const files = u.files === 1 ? t('1 file') : t('{n} files', { n: u.files.toLocaleString(language) })
  const sign = before === null || total === before ? '' : total > before ? '+' : '−'
  return [running(u) && files, before !== null && versus(sign + formatBytes(Math.abs(total - before), language))].filter(Boolean).join(', ')
}

/** The bars of one metric: what was counted, and the last one marked when it is
 *  today's. Bytes are in the unit of the highest, so the axis has whole ones. */
export function chartOf(language: string, metric: UsageMetric, u: Usage) {
  const counted = u.values.flatMap((v) => (v[metric] === null ? [] : [{ date: new Date(v.date), n: v[metric] }]))
  const highest = Math.max(1, ...counted.map((v) => v.n))
  const unit = metric === 'requests' ? 1 : 1024 ** Math.floor(Math.log(highest) / Math.log(1024))
  const month = u.unit === 'month'
  const label = written(language, month ? { month: 'long', year: 'numeric' } : { day: 'numeric', month: 'long' })
  const tick = written(language, month ? { month: 'short' } : { day: 'numeric', month: 'numeric' })
  return {
    // The chart leaves out the ticks that have no room.
    items: counted.map(({ date, n }) => ({ label: label.format(date), value: n / unit, tick: tick.format(date) })),
    marked: running(u) ? counted.length - 1 : undefined,
    formatValue: (n: number) => figureOf(language, metric, Math.round(n * unit)),
  }
}
