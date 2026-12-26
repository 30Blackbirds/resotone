// Who is signed in. 401 is "no session"; the editor's route guard sends the
// user to /login on it. It never returns a token. `canSwitch` says whether the
// provider lets the user choose again at login (the "Switch project" item),
// which only a single sign-on session can do; `kind` says which it is.
// `stepAsked` says this login was made to use a second sign-in step, so the page
// can tell a provider that sent the person back without one (US-R015).
//
// A Resotone account's name and address can change after sign-in (on My
// account, or by a confirmed new address), so for an account session they are
// read from the API here rather than from the cookie: the page asks this once
// when it loads.
export default defineEventHandler(async (event) => {
  const s = editorSettings()
  if (!s) throw createError({ statusCode: 404 })
  const at = await accessToken(event, s)
  const session = await editorSession(event, s)
  const { user, kind, stepAsked } = session.data
  if (!at || !user) throw createError({ statusCode: 401 })
  if (kind === 'account') {
    const res = await callApi(event, s, 'GET', 'me/account', undefined, at)
    if (res.status === 401) {
      await session.clear()
      throw createError({ statusCode: 401 })
    }
    const name = typeof res.body?.name === 'string' ? res.body.name : undefined
    const email = typeof res.body?.email === 'string' ? res.body.email : undefined
    if (res.status === 200 && (name !== user.name || email !== user.email)) {
      const fresh = { ...user, name, email }
      await session.update({ user: fresh })
      return { user: fresh, kind, canSwitch: false }
    }
    return { user, kind, canSwitch: false }
  }
  const o = oidcSettings()
  return { user, kind: 'sso', canSwitch: o ? await supportsSelectAccount(o) : false, stepAsked: stepAsked === true }
})
