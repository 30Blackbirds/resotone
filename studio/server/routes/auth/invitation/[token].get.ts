// What an invitation link invites to. No session: holding the link is the
// right to read it. Accepting needs a session and goes through /proxy.
export default defineEventHandler(async (event) => {
  const s = editorSettings()
  if (!s) throw createError({ statusCode: 404 })
  const token = getRouterParam(event, 'token') ?? ''
  if (!/^[\w-]{43}$/.test(token)) throw createError({ statusCode: 404 })
  const res = await callApi(event, s, 'GET', `invitation-links/${token}`)
  setResponseStatus(event, res.status)
  return res.body ?? {}
})
