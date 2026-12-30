// What every scenario gets: the installation it runs against, the people it
// talks about, the state its steps share, and the theme of its project.
//
// The theme: Studio's dark ramp is opt-in (<html data-theme="dark">, see
// app/assets/theme.css) rather than following the system setting, and Studio
// has no switch for it yet. The dark projects therefore set the attribute
// before the page's own scripts run, so each scenario and its accessibility
// check also cover the dark ramp; that check asserts the theme is really on
// (steps/common.ts). colorScheme is emulated as well, for anything that does
// follow the system.
import { randomBytes } from 'node:crypto'
import type { Cookie, Request } from '@playwright/test'
import { test as base, createBdd } from 'playwright-bdd'
import { Cast } from './people'
import { Receiver } from './receiver'
import { Site } from './site'
import type { Asset, Org, Project, Session } from './seed'
import { stack, type Installation } from './stack'

export interface Options {
  theme: 'light' | 'dark'
}

/** An organisation with its project, as a scenario set it up. */
export interface Workspace {
  org: Org
  project: Project
}

/** What a scenario's steps share. */
export class World {
  /** Organisations each part owns, in the order they were made. */
  workspaces = new Map<string, Workspace[]>()
  /** Sessions opened through the API, by part. */
  sessions = new Map<string, Session>()
  /** Invitations sent, by the part that sent them. */
  invitations = new Map<string, { id: string; org: Org }[]>()
  /** Links the scenario has opened, newest last. */
  opened: string[] = []
  /** Who is signed in in the scenario's browser, by part. */
  inBrowser?: string
  /** The browser's cookies right after signing in through the screen. */
  signedInCookies: Cookie[] = []
  /** Times the browser went to the sign-in provider. */
  providerVisits = 0
  /** The organisation the menu bar switched to. */
  switchedTo?: Workspace
  /** The file each part put in its project's bin. */
  binned = new Map<string, Asset>()
  /** The delivery key the scenario made. */
  deliveryKey = ''
  /** My app: the key it was set up with, and my recovery codes. */
  app = { secret: '', recoveryCodes: [] as string[] }
  /** Requests the page made, when a step records them. */
  requests: Request[] = []

  constructor(
    readonly installation: Installation,
    readonly tag: string,
    readonly cast: Cast,
  ) {}

  /** The part's first organisation and project. */
  workspace(role: string): Workspace {
    const w = this.workspaces.get(role)?.[0]
    if (!w) throw new Error(`"${role}" has no organisation in this scenario`)
    return w
  }

  session(role: string): Session {
    const s = this.sessions.get(role)
    if (!s) throw new Error(`"${role}" has no session in this scenario`)
    return s
  }
}

/** Tags that send a scenario to the installation without mail and single
 *  sign-on. */
export const BARE_TAG = '@bare'
/** The tag for the installation that requires a second sign-in step. */
export const STRICT_TAG = '@strict'

/** The tag for the Studio whose sign-in provider does not answer. */
export const PROVIDER_DOWN_TAG = '@provider-down'

/** The tag for a browser in another time zone than any project is given. */
export const LISBON_TAG = '@in-lisbon'

const installationOf = (tags: string[]): Installation => {
  if (tags.includes(BARE_TAG)) return stack.bare
  if (tags.includes(STRICT_TAG)) return stack.strict
  return tags.includes(PROVIDER_DOWN_TAG) ? stack.down : stack.full
}

export const test = base.extend<Options & { world: World; site: Site; receiver: Receiver }>({
  theme: ['light', { option: true }],
  page: async ({ page, theme }, use) => {
    if (theme === 'dark') {
      // In Chromium and WebKit this runs before <html> exists, so it is marked
      // as soon as it is added.
      await page.addInitScript(() => {
        const mark = () => document.documentElement?.setAttribute('data-theme', 'dark')
        mark()
        new MutationObserver(mark).observe(document, { childList: true })
      })
    }
    await use(page)
  },
  baseURL: async ({ $tags }, use) => {
    await use(installationOf($tags).studio)
  },
  timezoneId: async ({ timezoneId, $tags }, use) => {
    await use($tags.includes(LISBON_TAG) ? 'Europe/Lisbon' : timezoneId)
  },
  site: async ({ $tags }, use) => {
    const site = new Site(installationOf($tags))
    await use(site)
    await site.stop()
  },
  receiver: async ({}, use) => {
    const receiver = new Receiver()
    await use(receiver)
    await receiver.stop()
  },
  world: async ({ $tags }, use) => {
    // Lower case: the API stores addresses lower-cased, and the tag ends up in one.
    const tag = randomBytes(4).toString('hex')
    await use(new World(installationOf($tags), tag, new Cast(tag)))
  },
})

export const { Given, When, Then } = createBdd(test)
