// Where the person is: the organisations and projects they can open, the open
// organisation and project, and their role there (US-R023, US-R042). Signed in,
// it reads GET /api/v1/me; in dev mode, the local spaces. Switching changes
// only what this page names in X-Resotone-Project: never the session.
import type { Me } from '~/composables/useResonans'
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

export function useWorkspace() {
  const auth = useAuth()
  const { t } = useT()
  const spacesApi = useSpaces()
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
  const role = computed(() => project.value?.role ?? null)
  const projectOpen = computed(() => project.value !== null)
  /** Dev mode has one made-up organisation; only a signed-in person makes real ones. */
  const canCreateOrg = computed(() => auth.enabled.value)
  const canCreateProject = computed(() => !!org.value?.canCreateProject)

  async function loadMe(): Promise<void> {
    if (!auth.enabled.value || !auth.user.value) {
      me.value = null
      return
    }
    try {
      me.value = await useResonans().me()
      meError.value = false
    } catch {
      meError.value = true
    }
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
    if (!(await mayLeavePage())) return
    leaveProject()
    remember(orgId === DEV_ORG_ID ? null : orgId)
    track('organisation.switched')
    await navigateTo('/')
  }

  /** Opens a project in the editor, switching organisation when it is in
   *  another one (US-R042, US-R103). */
  async function openProject(p: WorkspaceProject) {
    if (!(await mayLeavePage())) return
    if (auth.enabled.value) spacesApi.pickProject({ id: p.id, name: p.name })
    else spacesApi.enter(p.id)
    remember(p.orgId === DEV_ORG_ID ? null : p.orgId)
    track('project.switched')
    await navigateTo('/content')
  }

  /** Back to the open organisation's projects. */
  async function allProjects() {
    if (!(await mayLeavePage())) return
    leaveProject()
    await navigateTo('/')
  }

  return { me, meError, orgs, org, project, role, projectOpen, canCreateOrg, canCreateProject, loadMe, switchOrg, openProject, allProjects, leaveProject }
}
