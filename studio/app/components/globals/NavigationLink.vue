<script setup lang="ts">
// What a navigation item links to (US-R152): a page with its slug, an address
// marked external, or a page that is gone. A page that could not be asked for
// is not called gone.
import { GTIcon } from '@grundtone/vue'
import { useTargets } from '~/composables/useTargets'
import type { NavItem } from '~/utils/globals'

const props = defineProps<{ link: NavItem['link'] }>()
const { t } = useT()
const targets = useTargets()
const page = computed(() => (props.link.kind === 'page' ? targets.get(props.link.target) : undefined))
</script>

<template>
  <span v-if="link.kind === 'url'" class="nl">
    <span class="nl__mono">{{ link.target }}</span>
    <span class="nl__muted">{{ t('external') }}</span>
  </span>
  <span v-else-if="page === undefined" class="nl__muted">{{ t('One moment…') }}</span>
  <span v-else-if="page === 'gone'" class="nl__flag">{{ t('page is gone') }}</span>
  <span v-else-if="page === 'unread'" class="nl__muted">{{ t('A name that could not be read') }}</span>
  <span v-else class="nl">
    <GTIcon name="file" size="sm" aria-hidden="true" />
    {{ page.title || page.slug }}
    <span class="nl__mono nl__muted">/{{ page.slug }}</span>
    <span v-if="page.status === 'draft'" class="nl__flag">{{ t('page is not published') }}</span>
  </span>
</template>

<style scoped>
.nl {
  display: inline-flex;
  align-items: center;
  gap: var(--space-xs, 6px);
  flex-wrap: wrap;
  overflow-wrap: anywhere;
}
.nl__mono {
  font-family: var(--rz-font-mono);
  font-size: 0.92em;
}
.nl__muted {
  color: var(--rz-text-muted);
}
.nl__flag {
  color: var(--rz-danger);
  font-size: 0.92em;
}
</style>
