/** The language of the address. Studio says which one its preview is in. */
export function useLanguage() {
  const route = useRoute()
  return computed<Language>(() => {
    if (route.path.startsWith('/preview/')) return isLanguage(route.query.locale) ? route.query.locale : 'en'
    return readAddress(route.path).language
  })
}
