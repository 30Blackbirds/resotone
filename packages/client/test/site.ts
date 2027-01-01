// A site that was built, and the Studio its preview is shown in.
import { spawn } from 'node:child_process'
import { createServer } from 'node:http'
import type { AddressInfo } from 'node:net'
import type { Browser } from 'playwright-core'
import { freePort } from './server.ts'

/** Starts a Node.js program that serves a site, and gives its address and what it has logged. */
export async function startSite(cwd: string, program: string, { args = () => [], ready = '/', env }: { args?: (port: string) => string[]; ready?: string; env: Record<string, string> }) {
  const port = String(await freePort())
  const url = `http://127.0.0.1:${port}`
  const running = spawn(process.execPath, [program, ...args(port)], { cwd, env: { ...env, HOST: '127.0.0.1', PORT: port } })
  const site = { url, log: '', stop: () => void running.kill() }
  for (const out of [running.stdout, running.stderr]) out.on('data', (line) => (site.log += line))
  for (let tries = 0; !(await fetch(url + ready).then(() => true, () => false)); tries++) {
    if (running.exitCode !== null || tries === 100) {
      site.stop()
      throw new Error(`the site did not start:\n${site.log}`)
    }
    await new Promise((done) => setTimeout(done, 100))
  }
  return site
}

interface Message { type: string; [name: string]: unknown }
type Studio = Window & { heard: Message[] }

/** The page Studio is: it shows the preview in a frame, and talks to it as Studio does. */
export async function startStudio() {
  const server = createServer((request, answer) => {
    const shown = new URL(request.url!, 'http://studio').searchParams.get('show')
    answer.setHeader('Content-Type', 'text/html').end(`<iframe src="${shown?.replaceAll('&', '&amp;')}" width="800" height="600"></iframe>
      <script>window.heard = []; addEventListener('message', (e) => heard.push(e.data))</script>`)
  })
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done))
  const url = `http://127.0.0.1:${(server.address() as AddressInfo).port}`

  /** Shows an address of the site in the frame. */
  async function show(browser: Browser, address: string) {
    const page = await browser.newPage()
    await page.goto(`${url}/?show=${encodeURIComponent(address)}`)
    return {
      page,
      site: page.frames()[1]!,
      /** What the bridge has said of this type. */
      heard: (type: string) => page.evaluate((type) => (window as unknown as Studio).heard.filter((m) => m.type === type), type),
      /** Waits until the bridge has said this. */
      hear: (message: Message) =>
        page.waitForFunction((wanted) => (window as unknown as Studio).heard.some((m) => Object.entries(wanted).every(([name, value]) => m[name] === value)), message),
      say: (message: Message) => page.evaluate((message) => window.frames[0]!.postMessage({ source: 'resotone-studio', v: 2, ...message }, '*'), message),
    }
  }
  return { url, show, stop: () => void server.close() }
}
