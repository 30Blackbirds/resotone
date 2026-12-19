// What the sign-in screens may offer: the API's settings (mail, self
// registration, the installation's name), and single sign-on when this server
// is configured for it. 404 in dev mode, like /auth/me.
export default defineEventHandler(async (event) => {
  const s = editorSettings()
  if (!s) throw createError({ statusCode: 404 })
  const res = await callApi(event, s, 'GET', 'auth/config')
  if (res.status !== 200 || !res.body) throw createError({ statusCode: 502, statusMessage: 'the Resotone API could not be reached' })
  // Single sign-on is offered only when this server can start it.
  return { ...res.body, sso: oidcSettings() !== null }
})
