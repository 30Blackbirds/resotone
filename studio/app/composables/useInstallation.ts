// What any signed-in person may know about the installation: its version, the
// Help links, the support address (US-R160-R163, US-R385). Read once; the
// settings change only when the server restarts.
import type { InstallationInfo } from '~/utils/shell'

export function useInstallation() {
  const info = useState<InstallationInfo | null>('installation', () => null)
  const failed = useState<boolean>('installation-failed', () => false)
  const loading = useState<Promise<void> | null>('installation-loading', () => null)

  /** Studio's own version, from the server it is served by; '' when that does
   *  not answer. It can be another than the API's (US-R163). */
  const studio = useState<string>('studio-version', () => '')

  function load(): Promise<void> {
    if (info.value) return Promise.resolve()
    if (!studio.value) {
      void $fetch<{ version?: string }>('/healthz')
        .then((h) => (studio.value = h.version ?? ''))
        .catch(() => {})
    }
    loading.value ??= useResonans()
      .installation()
      .then((i) => {
        info.value = i
        failed.value = false
      })
      .catch(() => {
        failed.value = true
      })
      .finally(() => {
        loading.value = null
      })
    return loading.value
  }

  return { info, failed, studio, load }
}
