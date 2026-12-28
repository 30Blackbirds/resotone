<script setup lang="ts">
// The menu of a page, the same on a row of the page tree and in the document
// bar (US-R125, US-R126). It offers what the person's role allows.
import { GTOverflowMenu, type OverflowMenuItem } from '@grundtone/vue'
import { usePageActions, usePageRights, type PageAction, type PageRef } from '~/composables/usePageActions'

const props = defineProps<{ page: PageRef; /** The one page of its type: it has no other title and no copy. */ single?: boolean }>()
const { t } = useT()
const { canEdit, canBin } = usePageRights()
const { run } = usePageActions()

const items = computed<OverflowMenuItem[]>(() => [
  ...(canEdit.value && !props.single
    ? [
        { value: 'rename', label: t('Rename'), icon: 'pencil' },
        { value: 'move', label: t('Move to folder'), icon: 'folder' },
        { value: 'duplicate', label: t('Duplicate'), icon: 'copy' },
      ]
    : []),
  ...(canBin(props.page) ? [{ value: 'bin', label: t('Move to Bin'), icon: 'trash', danger: true }] : []),
])
</script>

<template>
  <GTOverflowMenu
    v-if="items.length"
    :items="items"
    :aria-label="t('Actions for {title}', { title: page.title || t('Untitled') })"
    @select="(item: OverflowMenuItem) => run(item.value as PageAction, page)"
  />
</template>
