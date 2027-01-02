<script setup lang="ts">
import type { Component as ResotoneComponent } from '@resotone/nuxt'
import type { Component } from 'vue'
import BlockAction from './blocks/BlockAction.vue'
import BlockCards from './blocks/BlockCards.vue'
import BlockHero from './blocks/BlockHero.vue'
import BlockImage from './blocks/BlockImage.vue'
import BlockQuestions from './blocks/BlockQuestions.vue'
import BlockSection from './blocks/BlockSection.vue'
import BlockText from './blocks/BlockText.vue'

defineProps<{ blocks: ResotoneComponent[] }>()

/** Which file draws which component of Resotone. Add yours here. */
const drawnBy: Record<string, Component> = {
  hero: BlockHero,
  rich_text: BlockText,
  image: BlockImage,
  section_header: BlockSection,
  feature_grid: BlockCards,
  faq: BlockQuestions,
  cta: BlockAction,
}
const isDevelopment = import.meta.dev
</script>

<template>
  <template v-for="(block, i) in blocks" :key="block._key ?? i">
    <component
      :is="drawnBy[block._type]"
      v-if="drawnBy[block._type]"
      :block="block"
      :path="`components.${i}`"
      v-bind="resotoneAttrs({ key: block._key, component: block._type })"
    />
    <p v-else-if="isDevelopment" class="wrap"><code>{{ block._type }}</code> has no file in BlockList.vue, so visitors do not see it.</p>
  </template>
</template>
