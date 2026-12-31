<script setup lang="ts">
// One level of the page tree (US-R110): its folders, each with the level below
// it, then its pages. Lists in lists, so a screen reader says how deep it is.
import { GTButton, GTIcon } from '@grundtone/vue'
import FolderMenu from '~/components/editor/FolderMenu.vue'
import ReviewTag from '~/components/editor/ReviewTag.vue'
import PageMenu from '~/components/editor/PageMenu.vue'
import { typeIcon } from '~/utils/editor/contentType'
import type { Level } from '~/utils/editor/folders'
import { rowSchedule } from '~/utils/editor/status'
import type { PageFolder, TreeItem } from '~/utils/editor/types'
import { tabLabel } from '~/utils/names'

defineProps<{ level: Level; depth?: number; currentId?: string; canEdit?: boolean; isOpen: (f: PageFolder) => boolean; /** The folder a new page goes in. */ chosen: string | null }>()
const emit = defineEmits<{ open: [item: TreeItem]; toggle: [folder: PageFolder] }>()
const { t } = useT()
</script>

<template>
  <ul class="pt__list" :style="{ '--pt-depth': depth ?? 0 }">
    <li v-for="{ folder, level: below } in level.folders" :key="folder.id">
      <div class="pt__item pt__folder" :class="{ 'pt__folder--chosen': folder.id === chosen }">
        <GTButton variant="unstyled" class="pt__row" :aria-expanded="isOpen(folder)" :aria-current="folder.id === chosen ? 'true' : undefined" @click="emit('toggle', folder)">
          <GTIcon :name="isOpen(folder) ? 'chevron-down' : 'chevron-right'" size="sm" />
          <GTIcon name="folder" size="sm" />
          <span class="pt__title">{{ folder.name }}</span>
          <span class="rz-visually-hidden">{{ t('Folder') }}</span>
        </GTButton>
        <FolderMenu v-if="canEdit" class="pt__menu" :folder="folder" />
      </div>
      <template v-if="isOpen(folder)">
        <PageBranch
          v-if="below.folders.length || below.pages.length"
          :level="below" :depth="(depth ?? 0) + 1" :current-id="currentId" :can-edit="canEdit" :is-open="isOpen" :chosen="chosen"
          @open="(it: TreeItem) => emit('open', it)" @toggle="(f: PageFolder) => emit('toggle', f)"
        />
        <p v-else class="pt__none" :style="{ '--pt-depth': (depth ?? 0) + 1 }">{{ t('No pages in this folder') }}</p>
      </template>
    </li>
    <li v-for="it in level.pages" :key="it.id" class="pt__item" :class="{ 'pt__item--current': it.id === currentId }">
      <GTButton variant="unstyled" class="pt__row" :aria-current="it.id === currentId ? 'page' : undefined" @click="emit('open', it)">
        <GTIcon :name="typeIcon(it.type)" size="sm" />
        <span class="pt__title" :title="it.title">{{ it.title || t('Untitled') }}</span>
        <span v-if="it.problems" class="pt__flag" :title="t('Needs fixing before it can be published')">
          <GTIcon name="alert-triangle" size="sm" />
          <span class="rz-visually-hidden">{{ t('Needs fixing before it can be published') }}</span>
        </span>
        <ReviewTag v-if="it.review" :state="it.review" />
        <EditorStatusLamp :status="it.status" :schedule="rowSchedule(it)" dot-only />
        <span class="rz-visually-hidden">{{ tabLabel(it.type) }}</span>
      </GTButton>
      <PageMenu class="pt__menu" :page="it" />
    </li>
  </ul>
</template>

<style scoped>
.pt__list { list-style: none; margin: 0; padding: 0; }
.pt__item { display: flex; align-items: center; border-radius: 4px; }
.pt__item:hover { background: var(--rz-surface-2); }
.pt__folder--chosen { box-shadow: inset 2px 0 0 var(--rz-primary); }
.pt__item--current, .pt__item--current:hover { background: var(--rz-selection); color: var(--rz-on-selection); }
.pt__row { flex: 1; min-width: 0; display: flex; align-items: center; justify-content: flex-start; gap: 8px; min-height: 32px; padding: 0 8px 0 calc(8px + var(--pt-depth) * 16px); border-radius: 4px; }
.pt__row :deep(.gt-btn__content) { flex: 1; min-width: 0; gap: 8px; }
.pt__title { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-align: left; }
.pt__flag { flex: none; display: inline-flex; color: var(--rz-danger); }
.pt__item--current .pt__flag { color: inherit; }
/* The state of a review has no fill of its own: ink on the selection, in dark too. */
.pt__item--current :deep(.gt-badge) { outline-color: currentColor; }
.pt__menu { flex: none; }
.pt__menu :deep(.gt-overflow-menu__trigger) { min-width: 28px; min-height: 28px; padding: 0; color: inherit; }
.pt__none { margin: 0; padding: 6px 8px 6px calc(8px + var(--pt-depth) * 16px); font-size: 13px; color: var(--rz-text-muted); }
</style>
