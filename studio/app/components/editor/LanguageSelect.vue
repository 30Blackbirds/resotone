<script setup lang="ts">
// The language being edited (US-R120), in the bar of a page and of a global
// setting. A project with one language has nothing to choose.
import { GTSelect } from '@grundtone/vue'
import { useContentLanguages } from '~/composables/useContentLanguages'

const { t } = useT()
const { language, languages, options } = useContentLanguages()
</script>

<template>
  <GTSelect v-if="languages.length > 1" v-model="language" class="ls" placeholder="" size="sm" :aria-label="t('Language')" :options="options" />
</template>

<style scoped>
.ls {
  width: auto;
}
</style>
