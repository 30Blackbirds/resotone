<script setup lang="ts">
// A section opened as a window over the page (US-R101): almost the whole
// screen, the page showing at the margin, titled "<section> over <page>".
// It closes with the close box, Esc or a click on the margin; GTModal moves
// focus into it, keeps it there, and returns it to the menu bar on close.
// With unsaved changes, closing asks first (C2).
//
// The sections are the pages Studio already has, drawn inside the window;
// Media is the media library, Lists and Tags their own sections; Global
// settings is not built yet and says so.
import { GTConfirmDialog, GTModal } from '@grundtone/vue'
import { defineAsyncComponent, type Component } from 'vue'
import NotBuilt from '~/components/shell/NotBuilt.vue'
import { IN_OVERLAY } from '~/composables/useShell'
import { sections, type SectionId } from '~/utils/shell'

provide(IN_OVERLAY, true)

const { t } = useT()
const route = useRoute()
const shell = useShell()

// Loaded when first opened, each in the page's own chunk.
const BODIES: Record<SectionId, Component> = {
  media: defineAsyncComponent(() => import('~/components/shell/MediaSection.vue')),
  global: NotBuilt,
  components: defineAsyncComponent(() => import('~/pages/blocks.vue')),
  lists: defineAsyncComponent(() => import('~/components/shell/ListsSection.vue')),
  tags: defineAsyncComponent(() => import('~/components/shell/TagsSection.vue')),
  activity: defineAsyncComponent(() => import('~/pages/dashboard.vue')),
  settings: defineAsyncComponent(() => import('~/components/shell/SettingsSection.vue')),
}

// GTModal sets up focus and scroll lock when `open` changes, so an overlay
// named in the address at load opens after mounting, not with it.
const mounted = ref(false)
onMounted(() => (mounted.value = true))
const open = computed(() => mounted.value && shell.overlay.value !== null)

// Choosing files (US-R290): whoever awaits useMediaOverlay().open() gets the
// Media overlay. Closing or leaving it unanswered cancels the choice, and a
// choice made, or cancelled in the library, closes it.
const media = useMediaOverlay()
watch(
  () => media.state.open,
  (picking, was) => {
    if (picking) void shell.openSection('media')
    else if (was && shell.overlay.value === 'media') void shell.closeOverlay()
  },
)
watch(shell.overlay, (id) => {
  if (id !== 'media' && media.state.open) media.cancel()
})

/** What the page under the overlay is called. */
const under = computed(() => shell.pageTitle.value || routeTitle(route.path))
function routeTitle(path: string): string {
  if (path === '/content' || path === '/dashboard') return t('Content')
  return t('this page')
}

const label = computed(() => sections(t).find((s) => s.id === shell.overlay.value)?.label ?? '')
const title = computed(() => t('{section} over {page}', { section: label.value, page: under.value }))

function onUpdate(v: boolean) {
  if (!v) void shell.closeOverlay()
}
</script>

<template>
  <GTModal :open="open" :title="title" :close-label="t('Close')" transition="none" size="full" @update:open="onUpdate">
    <template #titlebar><span class="rz-overlay__esc" aria-hidden="true">esc</span></template>
    <div v-if="shell.overlay.value" class="rz-overlay" :data-section="shell.overlay.value">
      <div class="rz-overlay__page">
        <Suspense>
          <component :is="BODIES[shell.overlay.value]" :key="shell.overlay.value" v-bind="BODIES[shell.overlay.value] === NotBuilt ? { section: label } : {}" />
          <template #fallback>
            <p class="rz-overlay__loading" role="status">{{ t('Loading…') }}</p>
          </template>
        </Suspense>
      </div>
    </div>
  </GTModal>
  <GTConfirmDialog
    :open="shell.pending.value !== null"
    :title="t('Discard unsaved changes?')"
    :confirm-label="t('Discard')"
    :cancel-label="t('Keep editing')"
    destructive
    @confirm="shell.discardAndContinue()"
    @cancel="shell.keepEditing()"
    @update:open="(v: boolean) => !v && shell.keepEditing()"
  />
</template>
