// "The site stopped answering" (US-R114): Studio pings a v2 bridge and counts
// the site as stalled when no answer comes in time. Timers are passed in, so
// the rule can be tested without waiting.

export interface Timers {
  every: (fn: () => void, ms: number) => unknown
  stop: (handle: unknown) => void
  now: () => number
}

export const realTimers: Timers = {
  every: (fn, ms) => setInterval(fn, ms),
  stop: (h) => clearInterval(h as ReturnType<typeof setInterval>),
  now: () => Date.now(),
}

export class Heartbeat {
  private id = 0
  private lastPong = 0
  private handle: unknown = null
  stalled = false

  constructor(
    private readonly ping: (id: number) => void,
    private readonly onChange: (stalled: boolean) => void,
    private readonly timers: Timers = realTimers,
    private readonly intervalMs = 3000,
    private readonly timeoutMs = 8000,
  ) {}

  start(): void {
    this.stop()
    this.lastPong = this.timers.now()
    this.handle = this.timers.every(() => this.tick(), this.intervalMs)
  }

  stop(): void {
    if (this.handle !== null) this.timers.stop(this.handle)
    this.handle = null
    this.set(false)
  }

  pong(_id: number): void {
    this.lastPong = this.timers.now()
    this.set(false)
  }

  private tick(): void {
    if (this.timers.now() - this.lastPong > this.timeoutMs) this.set(true)
    this.ping(++this.id)
  }

  private set(v: boolean): void {
    if (v === this.stalled) return
    this.stalled = v
    this.onChange(v)
  }
}
