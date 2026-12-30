// The clock dates with a time are shown and typed on (US-R227): the project's
// time zone, or the person's own when it has none. One for the whole project.
import { cityOf, clockRange, knowsZone, ownZone } from '~/utils/zonedTime'

export function useTimeZone() {
  const { project } = useWorkspace()
  const { t } = useT()
  /** As the project's settings have it; '' for none, null until it is read. */
  const setting = useState<string | null>(`time-zone-${project.value?.id ?? ''}`, () => null)

  const shared = computed(() => !!setting.value && knowsZone(setting.value))
  const zone = computed(() => (shared.value ? setting.value! : ownZone()))
  /** Whose clock it is, for under a field: the first part stands out. */
  const said = computed<[string, string]>(() => {
    const names = { city: cityOf(zone.value), zone: zone.value }
    if (shared.value) return [t('{city} time', names), t('({zone}), as set for the project', names)]
    const own = t('Your own time zone: {city}', names)
    if (setting.value === null) return [own, `(${zone.value})`]
    if (setting.value) return [own, t('({zone}). This browser does not know the time zone of the project, {other}', { zone: zone.value, other: setting.value })]
    return [own, t('({zone}). The project has no time zone', names)]
  })
  /** The limits of a field with a range of days. The server counts them in the
   *  project's time zone, or in UTC; without knowing which, there are none. */
  const range = (f: { earliest?: string; latest?: string }) =>
    setting.value === null || (setting.value && !shared.value) ? {} : clockRange(f, setting.value || 'UTC', zone.value)

  /** Reads it again: it is changed in the project's settings. */
  async function load() {
    // Without an answer it is what was known so far.
    setting.value = await useResonans().timeZone().catch(() => setting.value)
  }

  return { setting, zone, shared, said, range, load }
}
