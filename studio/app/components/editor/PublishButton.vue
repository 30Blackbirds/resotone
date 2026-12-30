<script setup lang="ts">
// Publish with its other actions under the arrow. Who may not publish gets the
// actions that are theirs alone, in a menu of its own.
import { GTOverflowMenu, GTSplitButton } from '@grundtone/vue'
import type { OverflowMenuGroup, OverflowMenuItem } from '@grundtone/vue'

defineProps<{ groups: OverflowMenuGroup[]; canPublish: boolean; size?: 'sm'; loading?: boolean; disabled?: boolean }>()
const emit = defineEmits<{ publish: []; select: [item: OverflowMenuItem] }>()
const { t } = useT()
</script>

<template>
  <GTSplitButton
    v-if="canPublish"
    :size="size"
    :groups="groups"
    :menu-label="t('More publishing actions')"
    :loading="loading"
    :disabled="disabled"
    @click="emit('publish')"
    @select="(item: OverflowMenuItem) => emit('select', item)"
  >
    {{ t('Publish') }}
  </GTSplitButton>
  <GTOverflowMenu v-else-if="groups.length" :groups="groups" align="right" :aria-label="t('More publishing actions')" @select="(item: OverflowMenuItem) => emit('select', item)" />
</template>
