<script setup lang="ts">
// The menu bar (US-R100): where I am on the left, what I can open in the
// middle, and search, New, help and me on the right. Outside a project it
// names the organisation and its two pages; inside, the organisation and
// project as switchers and the project's sections, as the role allows.
import { GTIcon, GTIconButton, GTKbd } from '@grundtone/vue'
import { pickLanguage } from '~/i18n/languages'
import type { MenuEntry } from '~/components/shell/MenuButton.vue'
import { mayLeavePage } from '~/composables/useLeaveGuard'
import { desktopPages, featureList, helpItems, isSection, menuBarSections, newMenuItems, versionLine, type HelpItemId, type NewItemId } from '~/utils/shell'
import { initials } from '~/utils/workspace'

const { t, locale } = useT()
const route = useRoute()
const auth = useAuth()
const shell = useShell()
const ws = useWorkspace()
const installation = useInstallation()
const guide = useGettingStarted()
// Read again when a project opens: in development mode a request names no
// tenant until one is open, and the server refuses it until then.
watch(
  () => ws.project.value?.id,
  () => {
    void installation.load()
    void guide.load()
  },
  { immediate: true },
)

const ctx = computed(() => ({
  role: ws.role.value,
  projectOpen: ws.projectOpen.value,
  canCreateOrg: ws.canCreateOrg.value,
  canCreateProject: ws.canCreateProject.value,
}))
const bar = computed(() => menuBarSections(t, ws.role.value, guide.state.value?.dismissed === false))
const pages = computed(() => desktopPages(t))
// On a narrow screen the sections and the icon tools, or the two pages, are one
// menu: a word is never cut off (the style sheet below says from what width).
const placeItems = computed<MenuEntry[]>(() =>
  ws.projectOpen.value
    ? [...bar.value.words, ...bar.value.tools].map((s) => ({ id: s.id, label: s.label, group: 'sections', checked: shell.overlay.value === s.id }))
    : pages.value.map((p) => ({ id: p.path, label: p.label, group: 'pages', checked: route.path === p.path })),
)
function onPlace(e: MenuEntry) {
  if (isSection(e.id)) void shell.openSection(e.id)
  else void navigateTo(e.id)
}

// --- Organisation and project switchers (US-R023, US-R042) ---

const orgItems = computed<MenuEntry[]>(() => [
  ...ws.orgs.value.map((o) => ({
    id: `org:${o.id}`,
    label: o.name,
    group: 'orgs',
    checked: o.id === ws.org.value?.id,
    hint: String(o.projects.length),
  })),
  ...(ws.canCreateOrg.value ? [{ id: 'new-organisation', label: t('New organisation'), icon: 'plus', group: 'new' }] : []),
])

const projectItems = computed<MenuEntry[]>(() => [
  ...(ws.org.value?.projects ?? []).map((p) => ({
    id: `project:${p.id}`,
    label: p.name,
    group: 'projects',
    checked: p.id === ws.project.value?.id,
  })),
  { id: 'all-projects', label: t('All projects'), group: 'new' },
  ...(ws.canCreateProject.value ? [{ id: 'new-project', label: t('New project'), icon: 'plus', group: 'new' }] : []),
  // An owner or admin of the organisation keeps access through it (US-R049).
  ...(ws.project.value?.via === 'direct' && ws.org.value?.role === 'member' ? [{ id: 'leave-project', label: t('Leave project'), icon: 'log-out', group: 'leave' }] : []),
])

function onOrg(e: MenuEntry) {
  if (e.id === 'new-organisation') shell.openDialog('new-organisation')
  else void ws.switchOrg(e.id.slice('org:'.length))
}

function onProject(e: MenuEntry) {
  if (e.id === 'all-projects') void ws.allProjects()
  else if (e.id === 'new-project') shell.newProject()
  else if (e.id === 'leave-project') shell.openDialog('leave-project')
  else {
    const p = ws.org.value?.projects.find((x) => `project:${x.id}` === e.id)
    if (p && p.id !== ws.project.value?.id) void ws.openProject(p)
  }
}

/** How many organisations the person is invited to join (US-R037). */
const invited = computed(() => ws.me.value?.invitations.length ?? 0)

// --- New, Help and me (US-R102, US-R160-R163) ---

const newItems = computed(() => newMenuItems(t, ctx.value))
const help = computed(() => helpItems(t, installation.info.value, ws.project.value))
const features = computed(() => featureList(t, installation.info.value))
const version = computed(() => versionLine(t, installation.info.value, installation.failed.value, installation.studio.value))

function onNew(e: MenuEntry) {
  void shell.chooseNew(e.id as NewItemId)
}

const HELP_EVENTS = { documentation: 'help.link_opened', changelog: 'help.link_opened', report: 'help.report_opened', support: 'help.support_opened' } as const
function onHelp(e: MenuEntry) {
  const id = e.id as HelpItemId
  if (id === 'start') void shell.openSection('start')
  else if (id === 'api') shell.openDialog('api')
  else if (id === 'shortcuts') shell.openDialog('shortcuts')
  else track(HELP_EVENTS[id], { link: id })
}

const userName = computed(() => userLabel(auth.user.value) || t('Not logged in'))
// "Switch project" logs in again with the provider's account chooser. It is for
// a token that names its project itself (the legacy claim, US-R058): that
// project is not among one's own, so whoever has a project to open has no use
// for it.
const maySwitch = computed(() => auth.canSwitch.value && !!ws.me.value && ws.orgs.value.every((o) => !o.projects.length))
const userItems = computed<MenuEntry[]>(() => [
  { id: 'account', label: t('My account'), icon: 'user', group: 'me' },
  ...(ws.me.value ? [{ id: 'language', label: t('Language: {name}', { name: pickLanguage(locale.value).name }), icon: 'globe', group: 'me' }] : []),
  ...(maySwitch.value ? [{ id: 'switch', label: t('Switch project'), group: 'me' }] : []),
  { id: 'log-out', label: t('Log out'), icon: 'log-out', group: 'out' },
])
async function switchProject() {
  if (await mayLeavePage()) auth.switchProject()
}
function onUser(e: MenuEntry) {
  if (e.id === 'account') void navigateTo('/account')
  else if (e.id === 'language') shell.openDialog('language')
  else if (e.id === 'switch') void switchProject()
  else void shell.logOut()
}
</script>

<template>
  <header class="rz-mbar">
    <span class="rz-mbar__logo" aria-hidden="true">R</span>

    <ShellMenuButton menu-id="org" class="rz-mbar__place" :label="t('Organisations')" :heading="t('Organisations')" :items="orgItems" @select="onOrg">
      <template #trigger>
        <span class="rz-mbar__ini" aria-hidden="true">{{ initials(ws.org.value?.name || '') }}</span>
        <span class="rz-mbar__text rz-mbar__org" :class="{ 'rz-mbar__org--over': ws.project.value }">{{ ws.org.value?.name || t('Choose an organisation') }}</span>
        <GTIcon v-if="!ws.projectOpen.value" name="chevron-down" size="sm" />
      </template>
    </ShellMenuButton>
    <template v-if="ws.project.value">
      <span class="rz-mbar__sep" aria-hidden="true">/</span>
      <ShellMenuButton
        menu-id="project"
        class="rz-mbar__place"
        :label="t('Projects')"
        :heading="t('Projects in {org}', { org: ws.org.value?.name || '' })"
        :items="projectItems"
        @select="onProject"
      >
        <template #trigger>
          <span class="rz-mbar__text">{{ ws.project.value.name }}</span>
          <GTIcon name="chevron-down" size="sm" />
        </template>
      </ShellMenuButton>
    </template>

    <span class="rz-mbar__vsep" aria-hidden="true" />

    <ShellMenuButton menu-id="places" class="rz-mbar__fold" :label="t('Menu')" :heading="t('Menu')" :items="placeItems" icon-only @select="onPlace">
      <template #trigger><GTIcon name="menu" size="sm" /></template>
    </ShellMenuButton>
    <nav class="rz-mbar__words" :aria-label="ws.projectOpen.value ? ws.project.value?.name : t('Organisation')">
      <template v-if="ws.projectOpen.value">
        <template v-for="s in bar.words" :key="s.id">
          <button
            type="button"
            class="rz-mi"
            :class="{ on: shell.overlay.value === s.id }"
            :aria-current="shell.overlay.value === s.id ? 'page' : undefined"
            @click="shell.openSection(s.id)"
          >
            {{ s.label }}
          </button>
          <span v-if="s.id === 'start'" class="rz-mbar__vsep" aria-hidden="true" />
        </template>
      </template>
      <template v-else>
        <NuxtLink
          v-for="p in pages"
          :key="p.path"
          :to="p.path"
          class="rz-mi"
          active-class=""
          exact-active-class=""
          :class="{ on: route.path === p.path }"
          :aria-current="route.path === p.path ? 'page' : undefined"
        >
          {{ p.label }}
        </NuxtLink>
      </template>
    </nav>

    <span class="rz-mbar__space" />

    <button v-if="invited" type="button" class="rz-mi" aria-haspopup="dialog" @click="shell.openDialog('invitations')">
      <GTIcon name="mail" size="sm" />
      <span class="rz-mbar__label">{{ t('Invitations') }}</span>
      <span class="rz-mbar__muted">{{ invited }}</span>
    </button>

    <button type="button" class="rz-mi rz-mbar__search" :title="t('Search and go to')" @click="shell.togglePalette()">
      <GTIcon name="search" size="sm" />
      <span class="rz-mbar__muted rz-mbar__label">{{ t('Search') }}</span>
      <GTKbd keys="mod+k" aria-hidden="true" />
    </button>

    <ShellMenuButton menu-id="new" :label="t('New')" :heading="t('New')" :items="newItems" align="right" @select="onNew">
      <template #trigger>
        <GTIcon name="plus" size="sm" />
        <span class="rz-mbar__label">{{ t('New') }}</span>
      </template>
    </ShellMenuButton>

    <GTIconButton
      v-for="s in bar.tools"
      :key="s.id"
      variant="unstyled"
      size="sm"
      class="rz-mi rz-mi--icon rz-mbar__tool"
      :class="{ on: shell.overlay.value === s.id }"
      :icon="s.icon"
      :label="s.label"
      :aria-current="shell.overlay.value === s.id ? 'page' : undefined"
      @click="shell.openSection(s.id)"
    />

    <ShellMenuButton menu-id="help" :label="t('Help and resources')" :heading="t('Help and resources')" :items="help" align="right" icon-only @select="onHelp">
      <template #trigger>
        <GTIcon name="help-circle" size="sm" />
      </template>
      <template v-if="version" #footer>
        <dl v-if="features.length" class="rz-mbar__features" :aria-label="t('What is set up here')">
          <div v-for="f in features" :key="f.label"><dt>{{ f.label }}</dt><dd>{{ f.value }}</dd></div>
        </dl>
        <span class="rz-mbar__version">{{ version }}</span>
      </template>
    </ShellMenuButton>

    <span class="rz-mbar__vsep" aria-hidden="true" />

    <ShellMenuButton v-if="auth.enabled.value" menu-id="user" :label="userName" :heading="userName" :items="userItems" align="right" @select="onUser">
      <template #trigger>
        <span class="rz-mbar__who" aria-hidden="true">{{ initials(userName) }}</span>
        <span class="rz-mbar__name">{{ userName }}</span>
        <GTIcon name="chevron-down" size="sm" />
      </template>
    </ShellMenuButton>
    <span v-else class="rz-mbar__dev" :title="t('My account (development mode, no login)')">{{ t('Development mode') }}</span>
  </header>
  <p v-if="shell.logoutFailed.value" class="rz-mbar__error" role="alert">
    {{ t('Logout failed. You are still logged in.') }}
  </p>
</template>

<style scoped>
.rz-mbar {
  height: 36px;
  flex: none;
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 0 12px;
  background: var(--rz-surface);
  border-bottom: 1px solid var(--rz-ink);
  position: relative;
  z-index: var(--z-fixed);
}
/* To copy into a report, also where the menu itself is not selectable. */
.rz-mbar__version {
  user-select: text;
  cursor: text;
}
.rz-mbar__features {
  margin: 0 0 8px;
}
.rz-mbar__features > div {
  display: flex;
  justify-content: space-between;
  gap: 16px;
}
.rz-mbar__features dd {
  margin: 0;
}
.rz-mbar__logo {
  width: 20px;
  height: 20px;
  border-radius: 4px;
  background: var(--rz-theme-ink);
  color: var(--rz-selection);
  display: grid;
  place-items: center;
  font: 600 12px var(--rz-font-mono);
  margin-right: 8px;
  flex: none;
}
.rz-mbar__ini,
.rz-mbar__who {
  width: 18px;
  height: 18px;
  border-radius: 4px;
  border: 1px solid var(--rz-ink);
  display: grid;
  place-items: center;
  font: 600 10px var(--rz-font-mono);
  background: var(--rz-surface);
  color: var(--rz-text);
  flex: none;
}
.rz-mbar__who {
  border-radius: 50%;
}
.rz-mbar__sep {
  color: var(--rz-text-muted);
}
.rz-mbar__vsep {
  width: 1px;
  height: 20px;
  background: var(--rz-border-strong);
  margin: 0 4px;
  flex: none;
}
.rz-mbar__words {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: none;
}
.rz-mbar__fold {
  display: none;
}
/* When room is short the two names give way first, with an ellipsis; the
   sections never do. */
.rz-mbar__place {
  min-width: 0;
  flex: 0 1 auto;
}
.rz-mbar__place :deep(.gt-overflow-menu__trigger) {
  max-width: 100%;
}
.rz-mbar__place :deep(.rz-menu__trigger) {
  min-width: 0;
}
.rz-mbar__text {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
.rz-mbar__space {
  flex: 1;
}
.rz-mbar__muted {
  color: var(--rz-text-muted);
}
.rz-mbar__name {
  max-width: 160px;
  overflow: hidden;
  text-overflow: ellipsis;
}
/* Then the right side: Search is its icon and key, and the person's name their
   initials. The words stay for a screen reader: they are the buttons' names. */
@media (max-width: 1360px) {
  .rz-mbar__search .rz-mbar__label,
  .rz-mbar__name {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
}
/* Then the sections are one menu: with less room than this, the names of the
   organisation and the project would be nothing but an ellipsis in Danish. */
@media (max-width: 1200px) {
  .rz-mbar__words,
  .rz-mbar :deep(.rz-mbar__tool) {
    display: none;
  }
  .rz-mbar__fold {
    display: inline-flex;
  }
  .rz-mbar__search :deep(.gt-kbd) {
    display: none;
  }
}
@media (max-width: 600px) {
  .rz-mbar {
    padding: 0 8px;
    gap: 0;
  }
  .rz-mbar__logo {
    display: none;
  }
  .rz-mbar__label,
  .rz-mbar__org--over {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
}
.rz-mbar__dev {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 13px;
  color: var(--rz-text-muted);
  padding: 0 8px;
}
/* An open overlay starts under this line too (assets/grundtone.css). */
.rz-mbar__error {
  flex: none;
  box-sizing: border-box;
  height: 28px;
  margin: 0;
  padding: 4px 12px;
  white-space: nowrap;
  font-size: 13px;
  color: var(--rz-danger);
  background: var(--rz-surface);
  border-bottom: 1px solid var(--rz-border);
}
</style>
