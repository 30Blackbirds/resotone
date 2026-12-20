// Declines an invitation by its link. No session: holding the link is the
// right to decline it (US-R009).
export default defineEventHandler(async (event) => {
  const s = editorSettings()
  if (!s) throw createError({ statusCode: 404 })
  assertSameOrigin(event, s)
  const token = getRouterParam(event, 'token') ?? ''
  if (!/^[\w-]{43}$/.test(token)) throw createError({ statusCode: 404 })
  const res = await callApi(event, s, 'POST', `invitation-links/${token}/decline`)
  setResponseStatus(event, res.status)
  return res.body ?? {}
})
