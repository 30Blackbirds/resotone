// The steps, the prompt and the resources of Getting started (US-R300 to US-R306).
import { describe, expect, it } from 'vitest'
import { AGENT_STEPS, agentButton, agentPrompt, developerSteps, editorSteps, isDone, mayMark, resources, type PromptInput, type StepInput } from './gettingStarted'
import type { InstallationInfo } from './shell'
import { FRAMEWORKS, SOURCES } from './siteSnippets'
import { t } from '~/test/nuxt'
import { band } from '../../test/fake'

const NAME = band(0).name
const input: StepInput = {
  project: NAME,
  languages: ['da', 'en'],
  role: 'admin',
  framework: 'nuxt',
  source: 'new',
  site: { url: 'https://cms.example.com', studio: 'https://studio.example.com', projectId: 'p1', locale: 'da', type: 'page', slug: 'home' },
}
const steps = (change: Partial<StepInput> = {}) => developerSteps(t, { ...input, ...change })
const step = (id: string, change?: Partial<StepInput>) => steps(change).find((s) => s.id === id)!

describe('the eight steps (US-R300, US-R301)', () => {
  it('are in this order, and the first is always done and names the languages', () => {
    expect(steps().map((s) => s.title)).toEqual([
      'Create the project', 'Define your first content type', 'Write the first page', 'Create a Nuxt app',
      'Show content on the site', 'Turn on the live preview', 'Rebuild on publish', 'Invite your team',
    ])
    expect(isDone(steps()[0]!, [])).toBe(true)
    expect(steps()[0]!.text).toBe(`${NAME} is ready. Languages: da and en`)
    expect(steps({ languages: ['da'] })[0]!.text).toContain('Languages: da')
    expect(steps({ languages: ['da', 'en', 'de'] })[0]!.text).toContain('da, en and de')
    expect(isDone(step('page'), ['page'])).toBe(true)
    expect(isDone(step('page'), ['app'])).toBe(false)
  })

  it('lead to where each thing is done', () => {
    expect(steps().map((s) => s.action?.id)).toEqual([undefined, 'components', 'editor', undefined, undefined, 'preview', 'webhook', 'members'])
  })

  it('follow the kind of site and the framework (US-R302)', () => {
    expect(step('app', { source: 'existing', framework: 'astro' }).title).toBe('Connect your Astro site')
    expect(step('app', { framework: 'other' }).title).toBe('Create the site')
    expect(step('app', { framework: 'other', source: 'existing' }).title).toBe('Connect your site')
    expect(step('preview', { framework: 'sveltekit' }).code!.at(-1)!.code).toContain('http://localhost:5173/preview/')
  })

  it('say what each kind of site needs to have', () => {
    expect(step('app', { source: 'existing' }).text).toMatch(/^Install the package, and add these settings to the site\./)
    expect(step('app', { source: 'existing', framework: 'other' }).text).toMatch(/^Add these settings to the site\./)
    expect(step('content').text).toContain('A page that has moved sends its visitors on')
    expect(step('content', { framework: 'other' }).text).toContain('Fetch a page from the delivery API')
    // The page of a Nuxt site shows its drafts, so there is no file to add.
    expect(step('preview').text).toContain('The page above also shows drafts')
    expect(step('preview').code!.map((c) => c.title)).toEqual(['Preview URL'])
    expect(step('preview', { framework: 'next' }).text).toContain('Add a preview page')
  })

  it.each(FRAMEWORKS.flatMap((framework) => SOURCES.map((source) => ({ framework, source }))))('say where the keys may be: $framework, $source', (site) => {
    const { text } = step('app', site)
    expect(text).toContain('Check that .env is in .gitignore before you put the keys in')
    expect(text).toContain('The server of the live site needs the same settings')
  })

  it('offer nobody a place their role does not see', () => {
    expect(step('team', { role: 'developer' }).action).toBeUndefined()
    expect(step('team', { role: 'developer' }).text).toContain('An Admin of the project invites them')
    expect(step('rebuild', { role: 'editor' }).action).toBeUndefined()
    expect(step('rebuild', { role: 'publisher' }).action!.label).toBe('Open Webhooks')
    expect(step('rebuild', { role: 'developer' }).action!.label).toBe('Add a webhook')
  })
})

it('gives an editor three steps, and no promise of when the site shows a page (US-R304)', () => {
  expect(editorSteps(t).map((s) => [s.id, s.action?.id])).toEqual([['page', 'editor'], ['images', 'media'], ['publish', 'editor']])
  expect(editorSteps(t)[2]!.text).toContain('when it next reads it, or after its build')
})

it.each([['viewer', false], ['reviewer', false], ['editor', true], ['admin', true], [null, false]] as const)('lets a %s mark a step: %s', (role, may) => {
  expect(mayMark(role)).toBe(may)
})

describe('the prompt (US-R303)', () => {
  const given: PromptInput = { ...input, contentTypes: ['release'], components: ['hero', 'grid'] }

  it('names the project, its languages, its schema and what to do', () => {
    const text = agentPrompt(given)
    for (const part of [
      'Set up this Nuxt site', `Project: ${NAME} (p1)`, 'Languages: da, en, default da', 'Content types: release. Components: hero, grid',
      '$RESOTONE_URL/delivery/v1/schema', 'Create a Nuxt app in ./web', 'one render component per Resotone component', 'with a 404 for missing ones',
      'in draft mode only', 'RESOTONE_TOKEN', 'never commit them', 'tell me the preview URL', '--- Terminal\nnpm create nuxt@latest web\ncd web\nnpm install @resotone/nuxt',
      'Create a Nuxt app in ./web, and install @resotone/nuxt', 'The guide to @resotone/nuxt: https://', '--- app/pages/[...slug].vue',
    ]) expect(text).toContain(part)
    expect(text).not.toMatch(/rk_(pub|prv)_/)
    expect(text).not.toContain('no content type yet')
  })

  it('says so when there is no content type, and follows the kind of site', () => {
    expect(agentPrompt({ ...given, contentTypes: [], components: [] })).toMatch(/Content types: none yet\. Components: none yet[\s\S]*no content type yet\. Stop and ask me/)
    expect(agentPrompt({ ...given, source: 'existing' })).toContain('1. Work in the current site')
    expect(agentPrompt({ ...given, framework: 'next' })).toContain('Add the preview page at /preview/{type}/{slug}')
    expect(agentPrompt({ ...given, framework: 'other' })).not.toContain('@resotone/')
    expect(agentPrompt({ ...given, framework: 'other' })).toMatch(/^Set up this site to read[\s\S]*1\. Create the site in \.\/web/)
  })

  it('has a button that names the steps it marks', () => {
    expect(agentButton(t, steps())).toBe('Done, mark steps 4 to 6')
    expect(steps().slice(3, 6).map((s) => s.id)).toEqual(AGENT_STEPS)
  })
})

it('links to what the installation has an address for (US-R306)', () => {
  const info = { publicUrl: 'https://cms.example.com/', links: { documentation: 'https://example.com/docs', sourceCode: 'https://example.com/code' } } as InstallationInfo
  expect(resources(t, info).map((r) => r.href)).toEqual(['https://example.com/docs', 'https://cms.example.com/docs/v1/', 'https://example.com/code'])
  expect(resources(t, { ...info, links: {} }).map((r) => r.id)).toEqual(['api'])
  expect(resources(t, null)).toEqual([])
})
