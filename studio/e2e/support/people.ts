// The people a scenario talks about ("I", "the inviter", ...), taken from the
// rockfaker fixture (test/fake.ts), never written by hand. Every run of every
// scenario gets its own addresses: the stack's database outlives a scenario
// and six projects run the same scenario at once, so the fixture's address
// gets a +tag that no other run shares.
import { person } from '../../test/fake'

/** A rockfaker person as a scenario uses them: a name, a unique address and
 *  the password they sign up with. */
export interface Actor {
  name: string
  email: string
  password: string
}

/** Which fixture person plays which part, so a part is the same person in
 *  every scenario and two parts are never the same person. */
export const ROLES: Record<string, number> = {
  I: 3,
  'the inviter': 4,
  'someone else': 5,
  'another person': 6,
  'the editor': 8,
  'the reviewer': 10,
  'the publisher': 12,
}

/** The address with a +tag after the local part. */
export function tagged(email: string, tag: string): string {
  const at = email.lastIndexOf('@')
  if (at < 1) throw new Error(`not an address: ${email}`)
  return `${email.slice(0, at)}+${tag}${email.slice(at)}`
}

/** A password of exactly n characters, different per tag. */
export function passwordOf(n: number, tag: string): string {
  const base = `${tag}-correct-horse-battery-staple-`
  return base.repeat(Math.ceil(n / base.length)).slice(0, n)
}

export class Cast {
  private readonly actors = new Map<string, Actor>()
  constructor(private readonly tag: string) {}

  /** The person playing a part; the same object for the whole scenario. */
  get(role: string): Actor {
    const index = ROLES[role]
    if (index === undefined) throw new Error(`no part called "${role}"; known: ${Object.keys(ROLES).join(', ')}`)
    let actor = this.actors.get(role)
    if (!actor) {
      const p = person(index)
      actor = { name: p.name, email: tagged(p.email, `${this.tag}${index}`), password: passwordOf(14, `${this.tag}${index}`) }
      this.actors.set(role, actor)
    }
    return actor
  }
}
