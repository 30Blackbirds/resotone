// The installation's colours for the page, before anyone is signed in
// (US-R384). 404 in dev mode, like /auth/me: the page then asks the API itself.
export default defineEventHandler(async (event) => {
  const s = editorSettings()
  if (!s) throw createError({ statusCode: 404 })
  const res = await callApi(event, s, 'GET', 'installation/theme')
  if (res.status !== 200 || !res.body) throw createError({ statusCode: 502, statusMessage: 'the Resotone API could not be reached' })
  setResponseHeader(event, 'cache-control', 'private, max-age=60')
  return res.body
})
