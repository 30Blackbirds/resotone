import * as client from 'openid-client'

// The provider redirects back here. openid-client checks state, the PKCE
// verifier, the ID token's issuer, audience, expiry and nonce, and the `iss`
// response parameter when the provider sends one (RFC 9207). It does not check
// the ID token's signature for a token from the token endpoint, so verifyIdToken
// does, against the provider's published keys, before any claim is used.
// email and name are read from the ID token, or from UserInfo when it lacks them.
export default defineEventHandler(async (event) => {
  const s = oidcSettings()
  if (!s) throw createError({ statusCode: 404 })

  const tx = await loginTransaction(event, s)
  const { verifier, state, nonce, next, step } = tx.data
  // One use only: whatever happens below, this transaction is spent.
  await tx.clear()
  if (!verifier || !state || !nonce) {
    // No transaction: an expired login, a second tab, or a callback nobody
    // started here. Start over rather than guess.
    return sendRedirect(event, '/login?reason=expired', 302)
  }

  // The URL the provider redirected to, rebuilt from configuration — never
  // from the Host header, which a proxy or a client can set.
  const current = new URL(redirectUri(s))
  current.search = new URL(getRequestURL(event)).search

  let config
  try {
    config = await oidcConfig(s)
  } catch {
    return sendRedirect(event, '/login?reason=provider', 302)
  }

  let tokens
  try {
    tokens = await client.authorizationCodeGrant(config, current, {
      pkceCodeVerifier: verifier,
      expectedState: state,
      expectedNonce: nonce,
      idTokenExpected: true,
    })
  } catch {
    return sendRedirect(event, '/login?reason=refused', 302)
  }

  let user, endsAt
  try {
    if (!tokens.id_token) throw new Error('no ID token')
    const claims = await verifyIdToken(s, config, tokens.id_token, nonce)
    endsAt = signInEnds(s, claims)
    // email and name may come only from UserInfo. Its answer for another
    // subject refuses the login: the access token would act for someone else
    // than the editor shows.
    user = await editorUser(config, tokens.access_token, claims)
  } catch {
    return sendRedirect(event, '/login?reason=refused', 302)
  }
  await saveTokens(event, s, tokens, { user, endsAt, stepAsked: step === true })
  // Checked again here: a transaction stored before this rule existed was
  // checked by an older one.
  return sendRedirect(event, safeNext(next, s.editorUrl), 302)
})
