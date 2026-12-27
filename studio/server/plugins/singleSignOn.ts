// Reads the sign-in provider's discovery document at start, in the background:
// the server is up before the answer is, and stays up without it (US-R382).
export default defineNitroPlugin(() => {
  void startSingleSignOn()
})
