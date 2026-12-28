<script setup lang="ts">
// The menu of a folder in the page tree (US-R110, US-R126).
import { GTOverflowMenu, type OverflowMenuItem } from '@grundtone/vue'
import { useFolderActions, type FolderAction } from '~/composables/useFolderActions'
import { depthOf, MAX_DEPTH } from '~/utils/editor/folders'
import type { PageFolder } from '~/utils/editor/types'

const props = defineProps<{ folder: PageFolder }>()
const { t } = useT()
const { run } = useFolderActions()

const items = computed<OverflowMenuItem[]>(() => [
  { value: 'page', label: t('New page here'), icon: 'plus' },
  ...(depthOf(props.folder) < MAX_DEPTH ? [{ value: 'folder', label: t('New folder'), icon: 'folder-plus' }] : []),
  { value: 'rename', label: t('Rename'), icon: 'pencil' },
  { value: 'delete', label: t('Delete'), icon: 'trash', danger: true },
])
</script>

<template>
  <GTOverflowMenu :items="items" :aria-label="t('Actions for the folder {name}', { name: folder.name })" @select="(item: OverflowMenuItem) => run(item.value as FolderAction, folder)" />
</template>
