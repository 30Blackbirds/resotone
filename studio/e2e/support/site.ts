// A project's own site: the example of examples/visual-editing, one per
// scenario, since a site belongs to one project and has its key. It can be
// stopped, as a site on somebody's machine often is.
import { spawn, type ChildProcess } from 'node:child_process'
import { once } from 'node:events'
import { createServer, type AddressInfo } from 'node:net'
import { fileURLToPath } from 'node:url'
import type { Installation } from './stack'

const SERVER = fileURLToPath(new URL('../../../examples/visual-editing/server.mjs', import.meta.url))

async function freePort(): Promise<number> {
  const probe = createServer().listen(0, 'localhost')
  await once(probe, 'listening')
  const { port } = probe.address() as AddressInfo
  probe.close()
  await once(probe, 'close')
  return port
}

export class Site {
  private port = 0
  private running?: ChildProcess

  constructor(private readonly installation: Installation) {}

  /** Where it is, or will be once it is started. */
  async origin(): Promise<string> {
    this.port ||= await freePort()
    return `http://localhost:${this.port}`
  }

  async start(deliveryKey = '') {
    const origin = await this.origin()
    this.running = spawn(process.execPath, [SERVER], {
      env: { PORT: String(this.port), RESONANS_URL: this.installation.api, STUDIO_ORIGIN: this.installation.studio, RESONANS_DELIVERY_KEY: deliveryKey },
      stdio: ['ignore', 'pipe', 'ignore'],
    })
    await Promise.race([
      once(this.running.stdout!, 'data'), // it says where it listens
      once(this.running, 'exit').then(() => Promise.reject(new Error(`the example site did not start on ${origin}`))),
    ])
  }

  async stop() {
    if (!this.running || this.running.exitCode !== null) return
    const gone = once(this.running, 'exit')
    this.running.kill()
    await gone
  }
}
