// The names Changes and the preview show instead of what is stored (US-R168,
// US-R231).
import { beforeEach, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import { formatDate } from '~/composables/useT'
import { readLanguages, resetNuxt, stubNuxt } from '~/test/nuxt'

stubNuxt()
const locale = ref('en')
vi.stubGlobal('useT', () => ({ locale, t: (s: string) => s, dateTime: (iso: string, zone?: string) => formatDate('en', iso, true, zone) }))
vi.stubGlobal('useWorkspace', () => ({ project: ref({ id: 'p1' }) }))
vi.stubGlobal('useResonans', () => ({ request: vi.fn(), editor: {}, timeZone: async () => 'Asia/Tokyo', languages: async () => readLanguages(['da', 'en']) }))
vi.stubGlobal('useAssetPictures', () => ({}))
const { useNames } = await import('./useNames')
/** As a component on screen has it. */
const namesOf = () => {
  let names!: ReturnType<typeof useNames>['names']
  mount({ setup: () => ((names = useNames().names), () => null) })
  return names
}
const { useTimeZone } = await import('./useTimeZone')

beforeEach(() => {
  resetNuxt()
  locale.value = 'en'
})

it('a typed choice has its name in the language of Studio', () => {
  const field = { options: ['lp'], optionNames: { lp: { da: 'Vinylplade', en: 'Vinyl LP' } } }
  const names = namesOf()
  expect(names.choice(field, 'lp')).toBe('Vinyl LP')
  locale.value = 'da'
  expect(names.choice(field, 'lp')).toBe('Vinylplade')
  expect(names.choice(field, 'tape')).toBe('tape')
})

it('a date with a time is on the clock of the project', async () => {
  await useTimeZone().load()
  expect(namesOf().date('2027-01-15T18:30:00Z', true)).toContain('16 Jan 2027, 03:30')
})
