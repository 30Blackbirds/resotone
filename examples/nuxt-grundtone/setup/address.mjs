const thisComputer = /^(localhost|.+\.localhost|127(\.\d+){3}|\[::1\])$/

/**
 * The address of Resotone, or an error when a password must not be sent there: over http anybody
 * on the way can read it. On this computer there is nobody on the way.
 * @param {string} typed
 * @param {{ allowHttp?: boolean }} [options]
 */
export function resotoneAddress(typed, { allowHttp = false } = {}) {
  const url = URL.parse(typed)
  if (!url || !/^https?:$/.test(url.protocol)) throw new Error(`RESOTONE_URL is not a web address: ${typed}`)
  if (url.protocol === 'http:' && !allowHttp && !thisComputer.test(url.hostname)) {
    throw new Error(`${url.origin} is not encrypted, so your password could be read on the way. Use https in RESOTONE_URL. On a closed network you trust, set RESOTONE_ALLOW_HTTP=1.`)
  }
  return url.href
}
