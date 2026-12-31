// The system a webhook calls: it keeps what it is sent, and answers 200
// until a scenario says otherwise.
import { createHmac } from 'node:crypto'
import { once } from 'node:events'
import { createServer, type IncomingHttpHeaders, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'

export interface Call {
  headers: IncomingHttpHeaders
  body: string
}

export class Receiver {
  calls: Call[] = []
  status = 200
  private server?: Server

  async start() {
    this.server = createServer(async (req, res) => {
      const parts: Buffer[] = []
      for await (const part of req) parts.push(part as Buffer)
      this.calls.push({ headers: req.headers, body: Buffer.concat(parts).toString() })
      res.writeHead(this.status).end()
    }).listen(0, '127.0.0.1')
    await once(this.server, 'listening')
  }

  get url(): string {
    return `http://127.0.0.1:${(this.server!.address() as AddressInfo).port}/hook`
  }

  async stop() {
    if (!this.server) return
    this.server.closeAllConnections()
    this.server.close()
    await once(this.server, 'close')
  }
}

/** Whether a call is signed with the secret, as docs/webhooks.md says to check. */
export const signedWith = ({ headers, body }: Call, secret: string) =>
  headers['x-resotone-signature'] === `v1=${createHmac('sha256', secret).update(`${String(headers['x-resotone-timestamp'])}.${body}`).digest('hex')}`
