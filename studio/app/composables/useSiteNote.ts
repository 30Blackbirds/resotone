// What a person is told right after publishing when a build hook then rebuilds
// the site (US-R372): it shows the old content until the build is done. Asked
// for at that moment, so a hook added meanwhile counts; '' when none listens,
// and when it cannot be known.
export function useSiteNote() {
  const { t } = useT()
  return async (contentType: string): Promise<string> => {
    const builds = await useResonans().siteBuilds().catch(() => [])
    const follows = builds.some((b) => b.events.includes('published') && (!b.contentTypes.length || b.contentTypes.includes(contentType)))
    return follows ? t('The site is built again now, so it can take some minutes before the change is there.') : ''
  }
}
