// Getting started (US-R300 to US-R306): its views, the steps of each with
// their texts, and the prompt for a coding agent. Pure; StartSection draws it.
// The code of a step is in siteSnippets.ts.
import { atLeast } from '~/utils/workspace'
import { appSnippets, contentSnippets, KITS, previewAddress, previewSnippets, TERMINAL, type Framework, type SiteContext, type Snippet, type Source } from '~/utils/siteSnippets'
import { apiReferenceUrl, type InstallationInfo, type Translate } from '~/utils/shell'
import { mayChange, maySee } from '~/utils/settingsPages'

export type StepId = 'components' | 'page' | 'app' | 'content' | 'preview' | 'rebuild' | 'team' | 'images' | 'publish'
export type StartView = 'steps' | 'agent' | 'editors'

/** What the project and the person have said so far, as the API gives it. */
export interface GettingStarted {
  done: StepId[]
  source: Source | ''
  framework: Framework | ''
  dismissed: boolean
}

/** The page the examples fetch: null when nothing is published. */
export interface ExamplePage {
  page: { id: string; type: string; title: string; slug: string } | null
  /** The project's default language. */
  locale: string
}

/** Where the button of a step leads. */
export type StepAction = 'components' | 'editor' | 'media' | 'preview' | 'webhook' | 'members'

export interface Step {
  /** null for the first step, which is always done. */
  id: StepId | null
  title: string
  text: string
  code?: Snippet[]
  action?: { id: StepAction; label: string }
}

export interface StepInput {
  project: string
  languages: string[]
  role: string | null
  framework: Framework
  source: Source
  site: SiteContext
}

/** "da", "da and en", "da, en and de", in the reader's language. */
function named(t: Translate, all: string[]): string {
  const last = all.at(-1) ?? ''
  return all.length < 2 ? last : t('{first} and {last}', { first: all.slice(0, -1).join(', '), last })
}

/** The eight steps that connect a site (US-R301). */
export function developerSteps(t: Translate, s: StepInput): Step[] {
  const framework = KITS[s.framework].name
  const other = s.framework === 'other'
  const isNew = s.source === 'new'
  const app = isNew
    ? { title: other ? t('Create the site') : t('Create a {framework} app', { framework }), text: other ? t('Any language can read the delivery API. Give the site these settings') : t('Run this where you keep your projects, and put the settings in the new folder') }
    : { title: other ? t('Connect your site') : t('Connect your {framework} site', { framework }), text: other ? t('Add these settings to the site') : t('Install the package, and add these settings to the site') }
  return [
    { id: null, title: t('Create the project'), text: t('{project} is ready. Languages: {languages}', { project: s.project, languages: named(t, s.languages) }) },
    {
      id: 'components',
      title: t('Define your first content type'),
      text: t('Open Components and make a content type, for example page, with the fields your site needs'),
      action: { id: 'components', label: t('Open Components') },
    },
    {
      id: 'page',
      title: t('Write the first page'),
      text: t('Pick it in the page tree and fill it in. It stays a draft until you publish'),
      action: { id: 'editor', label: t('Open the editor') },
    },
    {
      id: 'app',
      title: app.title,
      text: `${app.text}. ${t('Make the two keys in Project settings > API keys: a Published key for the live site, and a Drafts and published key for the preview. Keep both on the server')}. ${t('Check that .env is in .gitignore before you put the keys in')}. ${t('The server of the live site needs the same settings, as it may not read .env')}`,
      code: appSnippets(s.framework, s.source, s.site),
    },
    { id: 'content', title: t('Show content on the site'), text: other ? t('Fetch a page from the delivery API and render its components') : t('Show each page at its address and render its components. A page that has moved sends its visitors on'), code: contentSnippets(s.framework, s.site) },
    {
      id: 'preview',
      title: t('Turn on the live preview'),
      text:
        s.framework === 'nuxt'
          ? t('The page above also shows drafts, under /preview, so the editor shows your site and follows what you type. It needs the Drafts and published key. Enter its address in Studio')
          : t('Add a preview page, so the editor shows your site and follows what you type. It needs the Drafts and published key. Then enter its address in Studio'),
      code: [...previewSnippets(s.framework, s.site), { title: t('Preview URL'), language: 'text', code: previewAddress(s.framework) }],
      action: { id: 'preview', label: t('Set the preview URL') },
    },
    {
      id: 'rebuild',
      title: t('Rebuild on publish'),
      text: t('Optional. For static sites: add a build hook, for example from Vercel'),
      ...(maySee('webhooks', s.role) && { action: { id: 'webhook', label: mayChange('webhooks', s.role) ? t('Add a webhook') : t('Open Webhooks') } }),
    },
    {
      id: 'team',
      title: t('Invite your team'),
      text: maySee('members', s.role)
        ? t('Editors write and publish, and do not need any of the steps above')
        : t('Editors write and publish, and do not need any of the steps above. An Admin of the project invites them'),
      ...(maySee('members', s.role) && { action: { id: 'members', label: t('Invite people') } }),
    },
  ]
}

/** The three steps of an editor (US-R304). */
export function editorSteps(t: Translate): Step[] {
  return [
    {
      id: 'page',
      title: t('Write the first page'),
      text: t('Pick a page in the tree, click on the site and type. It stays a draft until you publish'),
      action: { id: 'editor', label: t('Open the editor') },
    },
    {
      id: 'images',
      title: t('Add images'),
      text: t('Drop images into Media. Write the alt text once and it follows the image everywhere'),
      action: { id: 'media', label: t('Open Media') },
    },
    {
      id: 'publish',
      title: t('Publish'),
      text: t('Publish the page. The site shows it when it next reads it, or after its build'),
      action: { id: 'editor', label: t('Open the editor') },
    },
  ]
}

export const isDone = (step: Step, done: readonly StepId[]) => step.id === null || done.includes(step.id)

/** Only those who write in the project mark a step or choose for everybody. */
export const mayMark = (role: string | null | undefined) => atLeast(role, 'editor')

/** What the prompt asks an agent to do, and so what its button marks. */
export const AGENT_STEPS: readonly StepId[] = ['app', 'content', 'preview']

/** "Done, mark steps 4 to 6", with the numbers those steps have. */
export function agentButton(t: Translate, steps: readonly Step[]): string {
  const at = AGENT_STEPS.map((id) => steps.findIndex((s) => s.id === id) + 1)
  return t('Done, mark steps {from} to {to}', { from: Math.min(...at), to: Math.max(...at) })
}

export interface PromptInput {
  project: string
  languages: string[]
  framework: Framework
  source: Source
  site: SiteContext
  contentTypes: string[]
  components: string[]
}

/** The prompt for a coding agent (US-R303). It is in English whatever the
 *  interface is in, as the code it asks for. It names the settings that hold
 *  the keys, never a key. */
export function agentPrompt(p: PromptInput): string {
  const own = p.framework !== 'other'
  const { name, package: ours, packageGuide } = KITS[p.framework]
  const { site } = p
  const task = own ? `Set up this ${name} site to read content from Resotone.` : 'Set up this site to read content from Resotone.'
  const list = (all: string[]) => all.join(', ') || 'none yet'
  const commands = appSnippets(p.framework, p.source, site).filter((s) => s.title === TERMINAL)
  const code = [...commands, ...contentSnippets(p.framework, site), ...previewSnippets(p.framework, site)].map((s) => `--- ${s.title}\n${s.code}`).join('\n\n')
  const start =
    p.source === 'existing' ? 'Work in the current site' : own ? `Create a ${name} app in ./web` : 'Create the site in ./web, in the language the current folder suggests; ask when it suggests none'
  return `${task}

Context:
- Resotone URL: $RESOTONE_URL (${site.url})
- Studio: $RESOTONE_STUDIO (${site.studio})
- Project: ${p.project} (${site.projectId})
- Languages: ${p.languages.join(', ')}, default ${site.locale}
- Content types: ${list(p.contentTypes)}. Components: ${list(p.components)}
- The schema is at $RESOTONE_URL/delivery/v1/schema, with the header "Authorization: Bearer $RESOTONE_TOKEN"
${p.contentTypes.length ? '' : '- The project has no content type yet. Stop and ask me to make one in Studio before you write render components\n'}
Do this:
1. ${start}${ours ? `, and install ${ours}` : ''}
2. Read the schema and write one render component per Resotone component
3. Render pages by slug, with a 404 for missing ones. Send the visitor of a page that has moved to its new address
4. ${p.framework === 'nuxt' ? 'Keep /preview/{type}/{slug} for the preview. The package shows the draft there' : 'Add the preview page at /preview/{type}/{slug}'}, with the bridge in draft mode only: without a token that is valid it answers 404
5. Read the keys from RESOTONE_TOKEN and RESOTONE_PREVIEW_TOKEN, on the server only. Never write them in code, never commit them, never send them to a browser

${ours ? `The guide to ${ours}: ${packageGuide}\nThis` : 'There is no Resotone package for this, only HTTP. This'} works against this installation:

${code}

When done, tell me the preview URL to put in Project settings.`
}

/** The tiles under the steps, each only when the installation has its address. */
export function resources(t: Translate, info: InstallationInfo | null): { id: string; title: string; text: string; href: string }[] {
  const all = [
    { id: 'documentation', title: t('Documentation'), text: t('How to write, publish and organise content'), href: info?.links.documentation },
    { id: 'api', title: t('Delivery API'), text: t('Endpoints, filters, locales and the schema'), href: info ? apiReferenceUrl(info) : undefined },
    { id: 'source', title: t('Source code'), text: t('Resotone is open source. Read it, run it, file an issue'), href: info?.links.sourceCode },
  ]
  return all.filter((r): r is typeof r & { href: string } => !!r.href)
}
