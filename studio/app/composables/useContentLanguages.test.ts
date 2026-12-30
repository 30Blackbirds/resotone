// The language being edited (US-R120): which ones there are, which one it is,
// and the menu that chooses it.
import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { plugins, readLanguages, resetNuxt, stubNuxt } from '~/test/nuxt'

const { track } = vi.hoisted(() => ({ track: vi.fn() }))
vi.mock('~/utils/telemetry', () => ({ track }))
stubNuxt()
const project = ref({ id: 'p1' })
let stored: string[] | null
vi.stubGlobal('useWorkspace', () => ({ project }))
vi.stubGlobal('useResonans', () => ({ languages: async () => (stored ? readLanguages(stored) : Promise.reject(new Error('offline'))) }))
const { useContentLanguages } = await import('./useContentLanguages')
const LanguageSelect = (await import('~/components/editor/LanguageSelect.vue')).default

beforeEach(() => {
  resetNuxt()
  track.mockClear()
  project.value = { id: 'p1' }
  stored = []
})
async function languages(list: string[] | null = []) {
  stored = list
  const l = useContentLanguages()
  await l.load()
  return l
}
const menu = () => mount(LanguageSelect, { global: { plugins: [plugins] } })

describe('the languages of a project', () => {
  it('are its own, or Danish and English when it has no list', async () => {
    expect((await languages()).languages.value).toEqual(['da', 'en'])
    expect((await languages(['sv', 'nb'])).languages.value).toEqual(['sv', 'nb'])
  })

  it('stay as they were when they cannot be read', async () => {
    await languages(['sv', 'nb'])
    expect((await languages(null)).languages.value).toEqual(['sv', 'nb'])
  })

  // As the API: TestARequiredFieldIsAboutTheProjectsMainLanguage.
  it.each([
    [[], 'en'],
    [['sv', 'en'], 'en'],
    [['sv', 'nb'], 'sv'],
  ])('%s have the main language %s, which is the first one edited', async (list, main) => {
    const l = await languages(list)
    expect([l.main.value, l.language.value]).toEqual([main, main])
  })

  it('that is chosen stays between pages of the project, and is not that of another project', async () => {
    ;(await languages()).language.value = 'da'
    expect(track).toHaveBeenCalledWith('editor.language_switched', { locale: 'da' })
    expect(useContentLanguages().language.value).toBe('da')
    project.value = { id: 'p2' }
    expect(useContentLanguages().language.value).toBe('en')
  })

  it('that is removed from the project no longer shows (AC-7)', async () => {
    const l = await languages(['en', 'da', 'sv'])
    l.language.value = 'sv'
    await languages(['en', 'da'])
    expect(l.language.value).toBe('en')
    expect(l.options.value.map((o) => o.label)).toEqual(['English', 'Danish'])
  })
})

describe('the language menu (AC-1)', () => {
  it('is not there with one language', async () => {
    await languages(['da'])
    expect(menu().find('select').exists()).toBe(false)
  })
  it('names each language and changes the one being edited', async () => {
    const l = await languages(['da', 'sv'])
    const select = menu().get('select')
    expect(select.attributes('aria-label')).toBe('Language')
    expect(select.findAll('option').map((o) => o.text())).toEqual(['Danish', 'Swedish'])
    await select.setValue('sv')
    expect(l.language.value).toBe('sv')
  })
})
