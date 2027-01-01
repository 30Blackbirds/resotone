import { describe, expect, it } from 'vitest'
import { parseBridgeMessage } from '../visualEditing'
import { Heartbeat, type Timers } from './heartbeat'

const SRC = {}
const msg = (data: Record<string, unknown>) => parseBridgeMessage({ origin: 'https://s.example', source: SRC, data: { source: 'resotone-bridge', ...data } }, 'https://s.example', SRC)

describe('bridge protocol v1 and v2', () => {
  it('reads both versions', () => {
    expect(msg({ v: 1, type: 'ready', href: 'x' })).toEqual({ type: 'ready', href: 'x', version: 1, capabilities: ['select'] })
    expect(msg({ v: 1, type: 'select', path: 'data.title' })).toEqual({ type: 'select', path: 'data.title', key: null })
    expect(msg({ v: 1, type: 'text', path: 'data.title', value: 'x' })).toBeNull()
    expect(msg({ v: 2, type: 'ready', capabilities: ['select', 'inline', 3] })).toMatchObject({ version: 2, capabilities: ['select', 'inline'] })
    expect(msg({ v: 2, type: 'ready' })).toMatchObject({ capabilities: [] })
    expect(msg({ v: 2, type: 'select', key: 'card1', path: null })).toEqual({ type: 'select', key: 'card1', path: null })
    expect(msg({ v: 2, type: 'select', key: 'bad key' })).toBeNull()
    expect(msg({ v: 2, type: 'text', path: 'components.0.title', value: 'Hi' })).toEqual({ type: 'text', path: 'components.0.title', value: 'Hi' })
    expect(msg({ v: 2, type: 'text', path: 'components.0.title', value: 'x'.repeat(20001) })).toBeNull()
    expect(msg({ v: 2, type: 'pong', id: 3 })).toEqual({ type: 'pong', id: 3 })
    expect(msg({ v: 2, type: 'pong', id: '3' })).toBeNull()
    expect(msg({ v: 1, type: 'palette' })).toEqual({ type: 'palette' })
    expect(msg({ v: 2, type: 'palette', key: 'typed' })).toEqual({ type: 'palette' })
    expect(msg({ v: 2, type: 'other' })).toBeNull()
    expect(msg({ v: 3, type: 'ready' })).toBeNull()
  })
})

describe('heartbeat', () => {
  it('says the site stalled when pongs stop, and recovers on the next one', () => {
    let now = 0
    let tick: (() => void) | null = null
    const timers: Timers = { every: (fn) => { tick = fn; return 1 }, stop: () => { tick = null }, now: () => now }
    const pings: number[] = []
    const changes: boolean[] = []
    const hb = new Heartbeat((id) => pings.push(id), (s) => changes.push(s), timers, 1000, 2500)
    hb.start()
    now = 1000; tick!()
    hb.pong(1)
    now = 2000; tick!()
    now = 5000; tick!()
    expect(hb.stalled).toBe(true)
    expect(pings).toEqual([1, 2, 3])
    hb.pong(3)
    expect(changes).toEqual([true, false])
    hb.stop()
    expect(tick).toBeNull()
  })
})
