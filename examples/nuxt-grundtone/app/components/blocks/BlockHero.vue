<script setup lang="ts">
import type { BlockProps, HeroBlock } from '~/utils/blocks'

defineProps<BlockProps<HeroBlock>>()
</script>

<template>
  <GTHero class="hero-block" align="left" :heading-level="path === 'components.0' ? 1 : 2">
    <template v-if="block.eyebrow" #eyebrow>
      <span v-bind="resotoneAttrs({ path: `${path}.eyebrow`, text: true })">{{ block.eyebrow }}</span>
    </template>
    <template #title>
      <span v-bind="resotoneAttrs({ path: `${path}.heading`, text: true })">{{ block.heading }}</span>
    </template>
    <template v-if="block.subheading" #subtitle>
      <span v-bind="resotoneAttrs({ path: `${path}.subheading`, text: true })">{{ block.subheading }}</span>
    </template>
    <template v-if="block.ctaLabel && block.ctaHref" #actions>
      <SiteLink :href="block.ctaHref">
        <span v-bind="resotoneAttrs({ path: `${path}.ctaLabel`, text: true })">{{ block.ctaLabel }}</span>
      </SiteLink>
      <SiteLink v-if="block.secondaryCtaLabel && block.secondaryCtaHref" :href="block.secondaryCtaHref" variant="outlined">
        <span v-bind="resotoneAttrs({ path: `${path}.secondaryCtaLabel`, text: true })">{{ block.secondaryCtaLabel }}</span>
      </SiteLink>
    </template>
    <template v-if="block.image" #visual>
      <SiteImage :asset="block.image" sizes="(min-width: 80rem) 76rem, 100vw" first v-bind="resotoneAttrs({ path: `${path}.image` })" />
    </template>
  </GTHero>
</template>
