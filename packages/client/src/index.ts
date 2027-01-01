import { SERVER_ONLY } from './server-only-message.ts'

// For a browser that loads this file itself, or a bundler that was not told
// what it builds for.
if (typeof document !== 'undefined') throw new Error(SERVER_ONLY)

export { createClient, ResotoneError } from './client.ts'
export type { Client, ClientOptions, DraftOptions, PageOptions, ReadOptions } from './client.ts'
export type { Asset, Component, Link, Page, RichText } from './types.ts'
