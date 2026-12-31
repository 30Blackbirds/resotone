// Where the person is: the organisations and projects they can open, the open
// organisation and project, and their role there (US-R023, US-R042). Signed in,
// it reads GET /api/v1/me; in dev mode, the local spaces. Switching changes
// only what this page names in X-Resotone-Project: never the session.
import type { Me } from '~/composables/useResonans'
import { mayLeavePage, stayOnPage } from '~/composables/useLeaveGuard'
import {
  currentOrg as pickOrg,
  DEV_ORG_ID,
  findProject,
  workspaceFromMe,
  workspaceFromSpaces,
  type WorkspaceOrg,
  type WorkspaceProject,
} from '~/utils/workspace'

const LS_ORG = 'resotone.activeOrg'

/** One question at a time, however many calls got a 404. */
let checking = false

export function useWorkspace() {
  const auth = useAuth()
  const { t } = useT()
  const spacesApi = useSpaces()
  const { config, loadConfig } = useAccounts()
  const me = useState<Me | null>('me', () => null)
  const meError = useState<boolean>('me-error', () => false)
  const rememberedOrg = useState<string | null>('active-org', () =>
    typeof localStorage === 'undefined' ? null : localStorage.getItem(LS_ORG),
  )

  const orgs = computed<WorkspaceOrg[]>(() =>
    auth.enabled.value ? workspaceFromMe(me.value) : workspaceFromSpaces(spacesApi.spaces.value, t('Development')),
  )
  /** The id of the open project, or null on the overview. */
  const openId = computed<string | null>(() =>
    auth.enabled.value ? spacesApi.projectId.value || null : spacesApi.activeId.value || null,
  )
  const project = computed<WorkspaceProject | null>(() => findProject(orgs.value, openId.value))
  const org = computed<WorkspaceOrg | null>(() => pickOrg(orgs.value, openId.value, rememberedOrg.value))
  /** None in a copy that is not ready: nobody may do anything in it yet. */
  const role = computed(() => (project.value?.copying ? null : (project.value?.role ?? null)))
  const projectOpen = computed(() => project.value !== null)
  /** Dev mode has one made-up organisation; signed in, the installation says
   *  whether anyone may make one or only its operator (US-R022). */
  const canCreateOrg = computed(() => auth.enabled.value && config.value?.organisationCreation === true)
  const canCreateProject = computed(() => !!org.value?.canCreateProject)

  async function loadMe(): Promise<void> {
    if (!auth.enabled.value || !auth.user.value) {
      me.value = null
      return
    }
    try {
      const [fresh] = await Promise.all([useResonans().me(), loadConfig()])
      me.value = fresh
      meError.value = false
    } catch {
      meError.value = true
    }
  }

  /** Puts the interface in another language, here at once and on the account,
   *  so it follows the person to their next browser (US-R011). */
  async function chooseLanguage(code: string): Promise<void> {
    await useResonans().setLanguage(code)
    if (me.value) me.value = { ...me.value, person: { ...me.value.person, language: code } }
    track('account.language_chosen', { language: code })
  }

  function remember(orgId: string | null) {
    rememberedOrg.value = orgId
    if (orgId) localStorage.setItem(LS_ORG, orgId)
    else localStorage.removeItem(LS_ORG)
  }

  /** Leaves any open project. */
  function leaveProject() {
    if (auth.enabled.value) spacesApi.pickProject(null)
    else spacesApi.leave()
  }

  /** Shows another organisation's projects, leaving the open project. */
  async function switchOrg(orgId: string) {
    if (orgId === org.value?.id && !projectOpen.value) return
    if (await openOrg(orgId)) track('organisation.switched')
  }

  /** Goes to an organisation's projects; false when the person stayed with
   *  unsaved changes. */
  async function openOrg(orgId: string): Promise<boolean> {
    if (!(await mayLeavePage())) return false
    leaveProject()
    remember(orgId === DEV_ORG_ID ? null : orgId)
    await navigateTo('/')
    return true
  }

  /** Where a project opens: its home page in the editor, or its content when
   *  it has none, it could not be read, or the window is too narrow for the
   *  editor's columns (US-R041). */
  async function homeOf(id: string): Promise<string> {
    if (window.innerWidth < 768) return '/content'
    const home = await useResonans().homePage(id).catch(() => null)
    return home?.document ? `/${home.document.type}/${home.document.id}` : '/content'
  }

  /** Goes to where the open project opens: its home page in the editor. */
  async function openHome() {
    if (project.value) await navigateTo(await homeOf(project.value.id))
  }

  /** Opens a project on its home page, switching organisation when it is in
   *  another one (US-R042, US-R103). */
  async function openProject(p: WorkspaceProject) {
    if (!(await mayLeavePage())) return
    // Its home page is not told before the second step is used (US-R015), and
    // a copy that is not ready has none.
    const to = p.needsSecondStep || p.copying ? '/content' : await homeOf(p.id)
    if (auth.enabled.value) spacesApi.pickProject({ id: p.id, name: p.name })
    else spacesApi.enter(p.id)
    remember(p.orgId === DEV_ORG_ID ? null : p.orgId)
    track('project.switched')
    await navigateTo(to)
  }

  /** Back to the projects when the person can no longer open this one: they
   *  were removed, or it was deleted (US-R031). Asked after a 404, which may
   *  as well be about one page. A window over the page with unsaved changes says
   *  itself that they are kept, so it stays; the next 404 after it asks again. */
  async function leaveIfGone() {
    const open = openId.value
    if (checking || !auth.enabled.value || !open) return
    checking = true
    try {
      const fresh = await useResonans().me()
      if (openId.value !== open || findProject(workspaceFromMe(fresh), open)) return
      if (useShell().overlayDirty.value || !(await mayLeavePage({ askOnce: true }))) return
      me.value = fresh
      leaveProject()
      await navigateTo('/')
    } catch {
      // The call that got the 404 already says what is wrong.
    } finally {
      checking = false
    }
  }

  /** Asks how far the open project is, which is being copied (US-R319). A copy
   *  that failed is gone: then this goes to where it was started, which says
   *  why. */
  async function followCopy() {
    const copy = project.value
    if (!copy?.copying) return
    const fresh = await useResonans().me()
    if (openId.value !== copy.id) return
    const now = workspaceFromMe(fresh)
    const source = findProject(now, copy.copying.from)
    if (findProject(now, copy.id)) {
      me.value = fresh
      return
    }
    // The project is left before it is known to be gone, so no page of it opens.
    spacesApi.pickProject(source && { id: source.id, name: source.name })
    me.value = fresh
    await navigateTo(source ? { path: '/content', query: { overlay: 'settings', tab: 'danger' } } : '/')
  }

  /** Does what ends the person's access to the open project or organisation,
   *  and goes to the projects they still have. Unsaved changes are asked about
   *  first: false when the person stayed, and then nothing was done. */
  async function endAccess(act: () => Promise<unknown>): Promise<boolean> {
    if (!(await mayLeavePage())) return false
    try {
      await act()
    } catch (e) {
      stayOnPage()
      throw e
    }
    const at = org.value?.id ?? null
    // Read before the page is left, so the projects show no name that is gone.
    await loadMe()
    leaveProject()
    remember(orgs.value.some((o) => o.id === at) ? at : null)
    await navigateTo('/')
    return true
  }

  /** The open project is in another organisation now; the page stays. */
  async function moved(orgId: string) {
    remember(orgId)
    await loadMe()
  }

  /** Back to the open organisation's projects. */
  async function allProjects() {
    if (!(await mayLeavePage())) return
    leaveProject()
    await navigateTo('/')
  }

  return { me, meError, orgs, org, project, role, projectOpen, canCreateOrg, canCreateProject, loadMe, chooseLanguage, switchOrg, openOrg, openHome, openProject, allProjects, leaveProject, leaveIfGone, followCopy, endAccess, moved }
}
