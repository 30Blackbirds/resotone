<script setup lang="ts">
// Studio shell: a persistent dark rail (My Spaces / My organization on top; Help
// & inspiration and My account at the bottom) + a contextual light panel with the
// doc-type nav ONLY when inside a space.
const { t } = useT()
const route = useRoute()
const { active, leave, projectId, pickProject } = useSpaces()
const { schema, listDocuments, me } = useResonans()

// The doc-type panel shows only inside a space (not on landing/org/create).
const SHELL_ROUTES = ['/', '/organization', '/spaces/new']
const inSpace = computed(
  () => !!active.value && !SHELL_ROUTES.includes(route.path) && route.path !== '/login',
)

const { data: sch, error, refresh } = await useAsyncData('schema', () => schema())
// Space-switch → the schema (and its content-profile filtering) must refetch.
watch(() => active.value?.id, () => refresh())

function backToSpaces() {
  leave()
  navigateTo('/')
}

const auth = useAuth()
// Signed in: the projects this person can open, by organisation. The choice is
// sent as X-Resotone-Project; "" goes back to the token's own project.
const { data: meData } = await useAsyncData('me', () =>
  auth.enabled.value && auth.user.value ? me().catch(() => null) : Promise.resolve(null),
)
const projectChoices = computed(() =>
  (meData.value?.orgs ?? []).flatMap((o) => o.projects.map((p) => ({ id: p.id, name: p.name, org: o.name }))),
)
function onPickProject(e: Event) {
  const id = (e.target as HTMLSelectElement).value
  const p = projectChoices.value.find((c) => c.id === id)
  pickProject(p ? { id: p.id, name: p.name } : null)
  refresh()
}
// Initials from the signed-in name, address or subject; '?' when there is no
// session, so the avatar never shows someone else's letters from a previous login.
const initials = computed(() => {
  const label = userLabel(auth.user.value)
  return label ? label.slice(0, 2).toUpperCase() : '?'
})
// "Switch project" logs in again with the provider's account/organization
// choice. Only for a signed-in editor, and only when the provider offers it.
const showSwitch = computed(() => auth.enabled.value && auth.canSwitch.value && !!auth.user.value)
// Set when logout failed: the server kept the session, so the editor is
// still logged in, and says so rather than pretending otherwise.
const logoutFailed = ref(false)
async function logOut() {
  logoutFailed.value = false
  try {
    // With OIDC the browser is on its way to the login page already.
    if (await auth.signOut()) return
  } catch {
    logoutFailed.value = true
    return
  }
  await navigateTo('/login')
}

// Content types are not nav items: they are a column in the Content list and a
// choice when creating a document.
// One navy sidebar, as in the design prototype. Icons are 16px line icons
// (stroke 1.5), drawn inline so no icon package is needed.
const ICON = {
  home: 'M3 9l9-7 9 7v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z M9 22V12h6v10',
  doc: 'M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z M14 2v6h6',
  image: 'M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z M9 8.5a1 1 0 1 0 0 .01 M21 15l-5-5L5 21',
  blocks: 'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
  db: 'M12 3c4.4 0 8 1.1 8 2.5S16.4 8 12 8 4 6.9 4 5.5 7.6 3 12 3z M4 5.5v13C4 19.9 7.6 21 12 21s8-1.1 8-2.5v-13 M4 12c0 1.4 3.6 2.5 8 2.5s8-1.1 8-2.5',
  sliders: 'M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6',
  spaces: 'M3 3h18v18H3z',
  org: 'M3 21h18M5 21V7l7-4 7 4v14M9 9h1M14 9h1M9 13h1M14 13h1M9 17h6',
  hook: 'M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7 M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7',
  pen: 'M12 20h9 M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z',
  help: 'M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20z M9.1 9a3 3 0 0 1 5.8 1c0 2-3 3-3 3 M12 17h.01',
}
// The space's navigation, as in the design prototype: an overview and all
// content, then every content type the space uses ("Collections"), then the
// library and settings at the foot of the list.
const typeLabel = (type: string) => {
  const words = type.replace(/([a-z0-9])([A-Z])/g, '$1 $2').toLowerCase()
  return words.charAt(0).toUpperCase() + words.slice(1)
}
// "Pages" are the space's documents of type `page` (the prototype's page list),
// shown only when the space uses that type.
const hasPages = computed(() => !!sch.value?.docTypes.some((d) => d.type === 'page'))
const { data: pageDocs, refresh: refreshPages } = await useAsyncData(
  'nav-pages',
  () => (hasPages.value ? listDocuments('page').catch(() => []) : Promise.resolve([])),
  { watch: [hasPages] },
)
watch(() => route.path, (p) => { if (p.startsWith('/page/')) refreshPages() })
const pagesNav = computed(() => [
  { to: '/page', label: t('All pages'), icon: ICON.doc },
  ...(pageDocs.value ?? []).slice(0, 8).map((d) => ({ to: `/page/${d.id}`, label: d.title || d.slug, icon: ICON.home })),
])
const collectionsNav = computed(() => [
  { to: '/content', label: t('All content'), icon: ICON.doc },
  ...(sch.value?.docTypes ?? [])
    .filter((d) => d.type !== 'page')
    .map((d) => ({ to: `/${d.type}`, label: typeLabel(d.type), icon: ICON.pen })),
])
const libraryNav = computed(() => [
  { to: '/assets', label: t('Media'), icon: ICON.image },
  { to: '/blocks', label: t('Blocks'), icon: ICON.blocks },
  { to: '/datasources', label: t('Datasources'), icon: ICON.db },
  { to: '/settings', label: t('Settings'), icon: ICON.sliders },
])
// Settings has tabs; every tab page keeps the Settings item lit.
const SETTINGS_ROUTES = ['/settings', '/webhooks', '/members', '/tokens', '/profile']
const navOn = (to: string) => {
  if (to === '/settings') return SETTINGS_ROUTES.includes(route.path)
  // A page document lights its own row, not "All pages" as well.
  if (to === '/page') return route.path === '/page'
  return route.path === to || route.path.startsWith(`${to}/`)
}

// --- Help & inspiration (drop-up) + Sentry feedback ---
const showHelp = ref(false)
const { $reportProblem } = useNuxtApp()
async function reportProblem() {
  showHelp.value = false
  if ($reportProblem) await $reportProblem()
  else window.open('https://github.com/30Blackbirds/resotone/issues/new', '_blank')
}
</script>

<template>
  <div class="sb-shell">
    <!-- One navy sidebar: brand, then the space's navigation, then help and account. -->
    <aside class="sb-rail">
      <NuxtLink v-if="!inSpace" to="/" class="sb-rail__brand" title="resotone" @click="leave()">
        <span class="sb-rail__mark">R</span> <span>resotone</span>
      </NuxtLink>

      <nav v-if="!auth.enabled.value" class="sb-rail__nav" :aria-label="t('Workspace')">
        <NuxtLink to="/" class="sb-rail__item" active-class="" exact-active-class="" :class="{ on: route.path === '/' }" @click="leave()">
          <svg class="sb-rail__ic" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path :d="ICON.spaces" /></svg>
          <span>{{ t('My Spaces') }}</span>
        </NuxtLink>
        <NuxtLink to="/organization" class="sb-rail__item" :class="{ on: route.path === '/organization' }">
          <svg class="sb-rail__ic" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path :d="ICON.org" /></svg>
          <span>{{ t('My organization') }}</span>
        </NuxtLink>
      </nav>

      <!-- Inside a space: the space, and what it holds. -->
      <template v-if="inSpace">
        <NuxtLink to="/dashboard" class="sb-rail__space" active-class="" exact-active-class="">
          <span class="sb-rail__spaceavatar" aria-hidden="true">{{ (active?.name || '?').slice(0, 1) }}</span>
          <span>{{ active?.name }}</span>
        </NuxtLink>
        <nav class="sb-rail__nav" :aria-label="active?.name">
          <span v-if="hasPages" class="sb-rail__section">{{ t('Pages') }}</span>
          <NuxtLink v-for="item in hasPages ? pagesNav : []" :key="item.to" :to="item.to" class="sb-rail__item" active-class="" exact-active-class="" :class="{ on: navOn(item.to) }">
            <svg class="sb-rail__ic" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path :d="item.icon" /></svg>
            <span>{{ item.label }}</span>
          </NuxtLink>
          <span class="sb-rail__section">{{ t('Collections') }}</span>
          <NuxtLink v-for="item in collectionsNav" :key="item.to" :to="item.to" class="sb-rail__item" active-class="" exact-active-class="" :class="{ on: navOn(item.to) }">
            <svg class="sb-rail__ic" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path :d="item.icon" /></svg>
            <span>{{ item.label }}</span>
          </NuxtLink>
          <span class="sb-rail__gap" aria-hidden="true" />
          <NuxtLink v-for="item in libraryNav" :key="item.to" :to="item.to" class="sb-rail__item" active-class="" exact-active-class="" :class="{ on: navOn(item.to) }">
            <svg class="sb-rail__ic" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path :d="item.icon" /></svg>
            <span>{{ item.label }}</span>
          </NuxtLink>
          <p v-if="error" class="sb-rail__error" role="alert">
            {{ t('Could not load the schema. Is the backend running?') }}
          </p>
        </nav>
      </template>

      <div class="sb-rail__bottom">
        <!-- Help & inspiration: drop-up menu -->
        <div class="sb-help">
          <div v-if="showHelp" class="sb-help__menu">
            <div class="sb-help__title">{{ t('How can we help?') }}</div>
            <button type="button" class="sb-help__link" @click="reportProblem">{{ t('Report a problem') }}</button>
            <a class="sb-help__link" href="https://github.com/30Blackbirds/resotone#readme" target="_blank" rel="noopener">{{ t('Documentation') }}</a>
            <a class="sb-help__link" href="https://github.com/30Blackbirds/resotone/blob/main/CHANGELOG.md" target="_blank" rel="noopener">{{ t('Changelog') }}</a>
            <a class="sb-help__link" href="https://github.com/30Blackbirds/resotone/issues" target="_blank" rel="noopener">{{ t('Community') }}</a>
          </div>
          <button type="button" class="sb-rail__item" :class="{ on: showHelp }" @click="showHelp = !showHelp">
            <svg class="sb-rail__ic" aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path :d="ICON.help" /></svg>
            <span>{{ t('Help & inspiration') }}</span>
          </button>
        </div>

        <!--
          The account row is the only place the Studio says WHO it thinks you
          are. With login enabled it shows the signed-in address and can sign
          out; in dev mode (no auth service configured) it keeps the old static
          label rather than claiming an identity nobody proved.
        -->
        <label v-if="projectChoices.length" class="sb-rail__item sb-rail__project">
          <select :value="projectId" :aria-label="t('Project')" @change="onPickProject">
            <option value="">{{ t('Default project') }}</option>
            <option v-for="p in projectChoices" :key="p.id" :value="p.id">{{ p.org }} / {{ p.name }}</option>
          </select>
        </label>
        <button
          v-if="showSwitch"
          class="sb-rail__item"
          type="button"
          :title="t('Log in again and choose another project')"
          @click="auth.switchProject()"
        >
          <span>{{ t('Switch project') }}</span>
        </button>
        <button
          v-if="auth.enabled.value"
          class="sb-rail__item sb-rail__account"
          :title="userLabel(auth.user.value) || t('Not logged in')"
          type="button"
          @click="logOut"
        >
          <span class="sb-rail__avatar">{{ initials }}</span>
          <span>{{ auth.user.value ? `${userLabel(auth.user.value)} · ${t('Log out')}` : t('Log in') }}</span>
        </button>
        <div v-else class="sb-rail__item sb-rail__account" :title="t('My account (development mode, no login)')">
          <span class="sb-rail__avatar">?</span> <span>{{ t('My account') }}</span>
        </div>
        <!-- After the v-if/v-else pair, never between: a v-else pairs with the
             nearest v-if before it. -->
        <p v-if="logoutFailed" class="sb-rail__error" role="alert">
          {{ t('Logout failed. You are still logged in.') }}
        </p>
      </div>
    </aside>

    <main class="sb-main">
      <NuxtPage />
    </main>
  </div>
</template>

<style scoped>
.sb-shell {
  display: flex;
  height: 100vh;
}
.sb-rail {
  width: 248px;
  flex: none;
  background: var(--rz-rail-bg);
  color: var(--rz-rail-text);
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 16px 12px;
  overflow: auto;
}
.sb-rail__brand {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 44px;
  padding: 8px 10px;
  font-family: var(--rz-font-display);
  font-weight: 600;
  font-size: 17px;
  color: var(--rz-rail-text);
}
.sb-rail__mark {
  width: 28px;
  height: 28px;
  border-radius: 7px;
  background: var(--rz-gold);
  color: var(--rz-navy);
  display: grid;
  place-items: center;
  font-size: 15px;
}
.sb-rail__space {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 44px;
  padding: 8px 10px;
  border-radius: 8px;
  font-family: var(--rz-font-display);
  font-size: 17px;
  font-weight: 600;
  color: var(--rz-rail-text);
}
.sb-rail__space:hover {
  background: var(--rz-rail-raised);
}
.sb-rail__spaceavatar {
  width: 28px;
  height: 28px;
  flex: none;
  border-radius: 8px;
  background: var(--rz-gold);
  color: var(--rz-navy);
  display: grid;
  place-items: center;
  font-size: 15px;
  text-transform: uppercase;
}
.sb-rail__gap {
  height: 16px;
}
.sb-rail__nav {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.sb-rail__section {
  font-size: 13px;
  font-weight: 500;
  color: var(--rz-gold);
  padding: 24px 12px 8px;
}
.sb-rail__item {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 40px;
  padding: 0 12px;
  border-radius: 8px;
  font-size: 14.5px;
  color: var(--rz-rail-text);
  background: none;
  border: 0;
  cursor: pointer;
  font-family: inherit;
  text-align: left;
  width: 100%;
  transition: background-color 0.15s ease;
}
.sb-rail__item:hover {
  background: var(--rz-rail-raised);
}
.sb-rail__item:focus-visible {
  outline: 2px solid var(--rz-gold);
  outline-offset: 2px;
}
/* The signature: a red marker on the selected item. */
.sb-rail__item.on,
.sb-rail__item.router-link-active {
  background: var(--rz-rail-active-bg);
  color: var(--rz-rail-text);
  font-weight: 600;
}
.sb-rail__ic {
  flex: none;
  opacity: 0.8;
}
.sb-rail__bottom {
  margin-top: auto;
  padding-top: 16px;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.sb-rail__avatar {
  flex: none;
  width: 24px;
  height: 24px;
  border-radius: 999px;
  background: var(--rz-gold);
  color: var(--rz-navy);
  display: grid;
  place-items: center;
  font-size: 10px;
  font-weight: 600;
}
.sb-rail__account {
  cursor: default;
}
.sb-rail__project select {
  width: 100%;
  min-width: 0;
  background: transparent;
  color: inherit;
  border: 1px solid currentColor;
  border-radius: 4px;
  padding: 2px 4px;
  font: inherit;
}
.sb-rail__account span:last-child {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
button.sb-rail__account {
  cursor: pointer;
}
.sb-rail__error {
  margin: 4px 0 0;
  padding: 0 12px;
  font-size: 12.5px;
  color: var(--rz-primary-border);
}
/* Help drop-up */
.sb-help {
  position: relative;
}
.sb-help__menu {
  position: absolute;
  bottom: calc(100% + 8px);
  left: 0;
  right: 0;
  background: var(--rz-raised);
  color: var(--rz-text);
  border-radius: 10px;
  box-shadow: 0 14px 40px rgba(27, 26, 46, 0.35);
  padding: 8px 0;
  z-index: 40;
}
.sb-help__title {
  font-size: 12.5px;
  font-weight: 600;
  padding: 8px 14px 10px;
  border-bottom: 1px solid var(--rz-border);
  margin-bottom: 4px;
}
.sb-help__link {
  display: block;
  width: 100%;
  text-align: left;
  padding: 10px 14px;
  font-size: 13.5px;
  color: var(--rz-text);
  background: none;
  border: 0;
  cursor: pointer;
  font-family: inherit;
}
.sb-help__link:hover {
  background: var(--rz-primary-tint);
  color: var(--rz-primary-tint-text);
}
.sb-main {
  flex: 1;
  min-width: 0;
  overflow: auto;
  padding: 40px 40px 56px;
}
</style>
