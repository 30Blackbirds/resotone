/** The global settings, in the language of the page. A page is shown without them when they fail. */
export async function useSite() {
  const language = useLanguage()
  const { data } = await useFetch<Site>('/api/site', { query: { language }, key: 'site', default: () => ({ header: [], footer: [] }) })
  return data
}
