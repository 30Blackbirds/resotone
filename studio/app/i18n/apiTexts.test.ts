// The API's sentences in Studio's words (US-R011 AC-1): what the Go source can
// say about a document's rules, a component's settings, a webhook, a file and a
// CSV of list entries is in API_TEXTS, so no language shows it in English.
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'
import { apiText, errorText } from '~/utils/errorText'
import { translate } from '~/composables/useT'
import { t } from '~/test/nuxt'

const go = (path: string) => readFileSync(join(__dirname, '../../../internal', path), 'utf8')
const said = (path: string, call: RegExp) => [...go(path).matchAll(call)].map((m) => m[1] ?? m[2]!)
/** A format with values in it, as the API sends it. */
const sample = (format: string) => format.replaceAll('%d', '3').replaceAll('%v', '2.5').replaceAll('%q', '"abc"').replaceAll('%s', 'abc').replaceAll(String.raw`\"`, '"')
const daT = (key: string, params?: Record<string, string | number>) => translate('da', key, params)

const SETTING = /k\.add\((?:"[^"]*"|[^",]+), "[^"]*", "((?:\\.|[^"\\])*)"/g
const sentences = [
  // A rule names its field first (rules.go add); a nested one ends in what the
  // component must be, which the two sentences after it cover.
  ...['schema/rules.go', 'schema/fieldtypes.go', 'schema/navigation.go'].flatMap((f) => said(f, /c\.add\([^"]*(?:"\.\w+"[^"]*)?"[^"]*", "((?:\\.|[^"\\])*)"/g)).filter((s) => !s.endsWith('which %s')).map((s) => `%s ${s}`),
  '%s holds %q, which is not allowed here',
  '%s holds %q, which must be a %s',
  ...['schema/settings.go', 'schema/layout.go'].flatMap((f) => said(f, SETTING)).filter((s) => s !== '%s'),
  ...said('schema/component.go', /ErrName(?:Required|Invalid)\s*= errors\.New\("([^"]*)"\)/g),
  ...said('webhooks/webhooks.go', /invalid\("((?:\\.|[^"\\])*)"/g).filter((s) => !s.startsWith('bodyMode') && !s.startsWith('unknown') && !s.startsWith('contentTypes')),
  ...said('media/details.go', /"%w: ([^"]*)"/g),
  ...said('auth/secondstep.go', /SecondStepRefusal = "(this role [^"]*)"/g),
  ...said('components/lists.go', /Message: "(the project has no list )"/g).map((x) => `${x}abc`),
  ...['lists/csv.go', 'lists/import.go'].flatMap((f) => said(f, /Msg: (?:fmt\.Sprintf\()?(?:"((?:\\.|[^"\\])*)"|`([^`]*)`)/g)),
].map(sample)

describe("the API's sentences (US-R011 AC-1)", () => {
  it('reads them from the Go source at all', () => {
    expect(sentences.length).toBeGreaterThan(80)
  })

  it('are all known, and differ in Danish', () => {
    expect(sentences.filter((s) => apiText(t, s) !== s)).toEqual([])
    expect(sentences.filter((s) => apiText(daT, s) === s)).toEqual([])
  })

  it('keep their values, also when a value is a sentence', () => {
    expect(apiText(daT, 'Item 3 (Nordlys) needs a label')).toBe('Punkt 3 (Nordlys) mangler en tekst')
    expect(apiText(daT, 'title is longer than 60 characters')).toBe('title er længere end 60 tegn')
    expect(apiText(daT, 'Words uses bold and italic, which is not allowed here')).toBe('Words bruger fed og kursiv, som ikke er tilladt her')
    expect(apiText(daT, 'the default value breaks a rule: n is above 5')).toBe('standardværdien bryder en regel: n er over 5')
  })
})

describe('errorText (US-R011 AC-1)', () => {
  it("says the API's reason, or what kind of refusal it was", () => {
    expect(errorText(t, { statusCode: 400, data: { error: 'url must be https' } })).toBe('url must be https')
    expect(errorText(daT, { statusCode: 400, data: { error: 'url must be https' } })).toBe('Adressen skal være https')
    expect(errorText(t, new Error('fetch failed'))).toBe('We could not reach Resotone. Try again in a moment.')
    expect(errorText(t, { statusCode: 403, data: { error: 'requires role x' } })).toBe('You do not have permission to do this')
    expect(errorText(t, { statusCode: 404 })).toBe('It is no longer there. Reload and try again.')
    expect(errorText(t, { statusCode: 422, data: { error: 'odd' } })).toBe('Something in the form is not right. Check it and try again.')
    expect(errorText(t, { statusCode: 500, data: { error: 'internal error' } })).toBe('Something went wrong. Try again.')
  })
})
