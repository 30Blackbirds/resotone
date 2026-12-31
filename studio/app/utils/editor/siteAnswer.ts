// "The site did not answer" (US-R312). A frame does not say whether what is in
// it is the site or the browser's own error page, so when the site's bridge has
// said nothing for a while, Studio asks the site's origin for anything at all.
// Any answer, an error too, is a site without a bridge (US-R370). Until it
// answers it is asked again. Timers are passed in, as in heartbeat.ts.
import { realTimers, type Timers } from './heartbeat'

/** How long a request to the site may take. */
const PATIENCE = 5000

/** Whether anything answers there. The request is for the front page and has
 *  no path, token, cookie or referrer; what comes back cannot be read. */
export async function siteAnswers(origin: string): Promise<boolean> {
  try {
    await fetch(`${origin}/`, { mode: 'no-cors', credentials: 'omit', cache: 'no-store', referrerPolicy: 'no-referrer', signal: AbortSignal.timeout(PATIENCE) })
    return true
  } catch {
    return false
  }
}

export class SiteAnswer {
  private handle: unknown = null
  private ticks = 0
  private asking = false
  /** Each start and stop makes the answers to older questions void. */
  private turn = 0
  silent = false

  constructor(
    private readonly ask: () => Promise<boolean>,
    private readonly onChange: (silent: boolean) => void,
    /** The site answers, and its bridge does not; `back` when it was silent before. */
    private readonly onAnswer: (back: boolean) => void,
    private readonly timers: Timers = realTimers,
    private readonly everyMs = 5000,
    /** The bridge has this many of them to speak before the first question. */
    private readonly wait = 2,
  ) {}

  /** The site is being loaded. */
  start(): void {
    this.stop()
    this.ticks = 0
    this.handle = this.timers.every(() => void this.tick(), this.everyMs)
  }

  /** Its bridge spoke, or it is not wanted any more. */
  stop(): void {
    if (this.handle !== null) this.timers.stop(this.handle)
    this.handle = null
    this.turn++
    this.asking = false
    this.set(false)
  }

  private async tick(): Promise<void> {
    if (++this.ticks < this.wait || this.asking) return
    const mine = this.turn
    this.asking = true
    const answered = await this.ask()
    if (mine !== this.turn) return
    this.asking = false
    if (!answered) return this.set(true)
    const back = this.silent
    this.stop()
    this.onAnswer(back)
  }

  private set(v: boolean): void {
    if (v === this.silent) return
    this.silent = v
    this.onChange(v)
  }
}
