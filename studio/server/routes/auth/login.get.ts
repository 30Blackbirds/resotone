import * as client from 'openid-client'

// Starts the OIDC login: authorization code + PKCE (S256), with state and nonce.
export default defineEventHandler(async (event) => {
  const s = oidcSettings()
  if (!s) throw createError({ statusCode: 404 })

  // Only a path on this editor may be the destination after login; anything
  // else is replaced by the start page (see safeNext).
  const next = safeNext(getQuery(event).next, s.editorUrl)
  let config
  try {
    config = await oidcConfig(s)
  } catch {
    // The provider is down: back to the sign-in screen, which says so and
    // still offers a password (US-R382).
    return sendRedirect(event, `/login?reason=provider&next=${encodeURIComponent(next)}`, 302)
  }
  const verifier = client.randomPKCECodeVerifier()
  const state = client.randomState()
  const nonce = client.randomNonce()

  // `switch=1` asks the provider to let the user choose again (standard
  // `prompt=select_account`): with organizations, that is which project the new
  // token is for. The tenant still comes only from the verified token.
  const switching = getQuery(event).switch === '1'
  // `step=1` asks for a second sign-in step with the configured parameters
  // (US-R015). They pass through the browser, which can drop them: whether the
  // step was used is read by the API from the token alone.
  const step = getQuery(event).step === '1'

  const tx = await loginTransaction(event, s)
  await tx.update({ verifier, state, nonce, next, step })

  const url = client.buildAuthorizationUrl(config, {
    redirect_uri: redirectUri(s),
    scope: s.scopes,
    code_challenge: await client.calculatePKCECodeChallenge(verifier),
    code_challenge_method: 'S256',
    state,
    nonce,
    // The token and refresh calls inherit the resource from the grant.
    ...(s.resource ? { resource: s.resource } : {}),
    ...(step ? s.secondStepParams : {}),
    ...(switching ? { prompt: 'select_account' } : {}),
  })
  return sendRedirect(event, url.href, 302)
})
