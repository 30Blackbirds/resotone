import { describe, expect, it } from 'vitest'
import { t } from '~/test/nuxt'
import { organisation, person } from '../../test/fake'
import { addressFrom, addressRefusal, changeRefusal, emailList, restoreNote } from './organisations'

const refused = (statusCode: number, code?: string) => ({ statusCode, data: { code } })

describe('an address (US-R021)', () => {
  it('is proposed from the name, in the shape the server takes', () => {
    expect(addressFrom(organisation(2).name)).toBe('kulturskolen-nephew')
    expect(addressFrom('')).toBe('')
    expect(addressFrom(`${'a'.repeat(39)} b`)).toBe('a'.repeat(39))
  })

  it('is said to be taken or wrong under its field, and nothing else is', () => {
    expect(addressRefusal(t, refused(409, 'address_taken'))).toMatch(/taken/)
    expect(addressRefusal(t, refused(400))).toMatch(/2 to 40 lowercase letters/)
    expect(addressRefusal(t, refused(409))).toBe('')
    expect(addressRefusal(t, refused(500))).toBe('')
  })
})

it.each([
  [refused(409, 'last_owner'), /Promote another owner first, or delete the organisation/],
  [refused(409, 'organisation_deleted'), /just been deleted/],
  [refused(409, 'too_many_projects'), /as many projects as it can have/],
  [refused(409, 'single_project'), /runs one project/],
  [refused(409, 'project_moved'), /just been moved/],
  [refused(409, 'project_duplicating'), /being duplicated/],
  [refused(409, 'project_copying'), /being copied/],
  [refused(409, 'members_missing'), /members of the project have changed/],
  [refused(403), /You may not do this/],
  [refused(404), /no longer there/],
  [refused(412), /Changed by someone else/],
  [new Error('down'), /Something went wrong/],
])('says why a change was refused, and what to do: %o', (e, say) => {
  expect(changeRefusal(t, e)).toMatch(say)
})

it('says for how long something can be restored', () => {
  expect(restoreNote(t, 30)).toContain('for 30 days')
  expect(restoreNote(t, 0)).toContain('until the administrator')
  expect(restoreNote(t, undefined)).toContain('for a limited time')
})

it('reads the addresses of a comma-separated field, each once', () => {
  const [a, b] = [person(0).email, person(1).email]
  expect(emailList(` ${a}, ${b},${a} ,`)).toEqual({ emails: [a, b], wrong: [] })
  expect(emailList(`${a}, not-one`)).toEqual({ emails: [a], wrong: ['not-one'] })
  expect(emailList('')).toEqual({ emails: [], wrong: [] })
})
