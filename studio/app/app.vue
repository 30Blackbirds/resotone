<script setup lang="ts">
// Studio's shell (US-R100): the menu bar on top and the page under it, on the
// desk. Sections open as an overlay over the page; ⌘K, the shortcuts, the API
// reference and the create dialogs are windows on top. The sign-in screens
// (page meta `bare`) stand alone, without the shell, and ask the API for
// nothing: nobody is signed in yet.
import { GTToastContainer } from '@grundtone/vue'

const route = useRoute()
const auth = useAuth()
const ws = useWorkspace()
const { enter } = useArrival()
const step = useSecondStep()
const bare = computed(() => route.meta.bare === true)
/** The open project, while it is being copied: no page of it works yet. The
 *  overview and My account belong to no project. */
const copying = computed(() => (['/', '/organization', '/account'].includes(route.path) ? null : (ws.project.value?.copying && ws.project.value) || null))
/** Something else is shown than the page of the address. */
const inPlaceOfPage = computed(() => step.inPlaceOfPage.value || !!copying.value)
/** The page has parts of its own that fill the window under the menu bar. */
const fill = computed(() => route.meta.fill === true && !inPlaceOfPage.value)

// The page's language and a title for every screen (WCAG 3.1.1, 2.4.2): a
// screen reader picks its voice from the first and announces the second.
const { t, locale } = useT()
useHead({
  htmlAttrs: { lang: locale },
  titleTemplate: (title?: string) => (title ? `${title} · Resotone` : 'Resotone'),
})

// Who the signed-in person is and what they can open; a first sign-in goes to
// what it was invited to. An account signs in
// without leaving the page, so this follows the user.
watch(
  () => [bare.value, auth.user.value?.sub] as const,
  ([isBare]) => {
    if (!isBare) void enter()
  },
  { immediate: true },
)

useShellKeys(computed(() => !bare.value))
</script>

<template>
  <GTToastContainer position="bottom-right" :close-label="t('Close')" />
  <NuxtPage v-if="bare" />
  <div v-else class="rz-app">
    <ShellMenuBar />
    <main class="rz-main" :class="{ 'rz-main--project': ws.projectOpen.value && !fill, 'rz-main--fill': fill }">
      <ShellSecondStepScreen v-if="step.inPlaceOfPage.value" />
      <ShellCopyingScreen v-else-if="copying" :key="copying.id" :project="copying" />
      <NuxtPage v-else />
    </main>
    <ShellOverlay v-if="!inPlaceOfPage" />
    <ShellCommandPalette />
    <ShellShortcutsDialog />
    <ShellApiReferenceDialog />
    <ShellCreateDialog kind="project" />
    <ShellCreateDialog kind="organisation" />
    <EditorNewDocumentDialog />
    <EditorBinDialog />
    <EditorPageDialogs />
    <EditorFolderDialogs />
    <ShellLanguageDialog />
    <ShellInvitationsDialog />
    <ShellLeaveProjectDialog />
    <ShellSecondStepDialog />
    <ShellLeaveDialog />
  </div>
</template>

<style scoped>
.rz-app {
  display: flex;
  flex-direction: column;
  height: 100vh;
}
/* Outside a project the pages are windows on the dotted desk; inside one,
   the project's page fills the space under the menu bar. */
.rz-main {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 32px;
}
.rz-main--project {
  background: var(--rz-bg);
  padding: 32px 40px 56px;
}
.rz-main--fill {
  padding: 0;
}
</style>
