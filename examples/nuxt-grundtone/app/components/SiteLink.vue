<script setup lang="ts">
import { NuxtLink } from '#components'

/** A button that is a link an editor typed: an address of this site, or of another. */
const { href } = defineProps<{ href: string; variant?: 'primary' | 'outlined' }>()
const language = useLanguage()
const to = computed(() => hrefOf(href, language.value))
</script>

<template>
  <GTButton v-if="to" :as="NuxtLink" :to="to" :variant="variant ?? 'primary'" size="lg"><slot /></GTButton>
</template>
