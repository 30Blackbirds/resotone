<script setup lang="ts">
// What a navigation item links to (US-R152): a page with its slug, an address
// marked external, or a page that is gone.
import { GTIcon } from '@grundtone/vue'
import type { LinkView } from '~/utils/globals'

defineProps<{ view: LinkView }>()
const { t } = useT()
</script>

<template>
  <span v-if="view.kind === 'url'" class="nl">
    <span class="nl__mono">{{ view.url }}</span>
    <span class="nl__muted">{{ t('external') }}</span>
  </span>
  <span v-else-if="view.kind === 'page'" class="nl">
    <GTIcon name="file" size="sm" aria-hidden="true" />
    {{ view.title }}
    <span class="nl__mono nl__muted">/{{ view.slug }}</span>
    <span v-if="!view.published" class="nl__flag">{{ t('page is not published') }}</span>
  </span>
  <span v-else class="nl__flag">{{ t('page is gone') }}</span>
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
