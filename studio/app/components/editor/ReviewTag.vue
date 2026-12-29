<script setup lang="ts">
// Where a page is in its review, beside its lamp (US-R164, US-R167). Words, so
// it is never told by a colour alone.
import { GTBadge } from '@grundtone/vue'
import { reviewLabel } from '~/utils/editor/review'
import type { ReviewState } from '~/utils/editor/types'

defineProps<{ state: ReviewState }>()
const { t } = useT()
</script>

<template><GTBadge variant="neutral" outlined size="sm">{{ reviewLabel(t, state) }}</GTBadge></template>
