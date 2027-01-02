<script setup lang="ts">
import { PortableText, type PortableTextVueComponents } from '@portabletext/vue'
import type { Asset } from '@resotone/nuxt'
import { h } from 'vue'
import SiteImage from '../SiteImage.vue'
import type { BlockProps, TextBlock } from '~/utils/blocks'

defineProps<BlockProps<TextBlock>>()

const language = useLanguage()
const parts = computed<Partial<PortableTextVueComponents>>(() => ({
  ...richTextParts(language.value),
  types: {
    image: ({ value }: { value: { asset?: Asset } }) => (value.asset ? h(SiteImage, { asset: value.asset, sizes: '(min-width: 46rem) 42rem, 100vw' }) : null),
  },
}))
const isDevelopment = import.meta.dev
</script>

<template>
  <section class="wrap site-block">
    <div class="prose text" v-bind="resotoneAttrs({ path: `${path}.value` })">
      <!-- In development the console names a part that is not drawn. -->
      <PortableText :value="(block.value ?? []) as never" :components="parts" :on-missing-component="isDevelopment ? undefined : false" />
    </div>
  </section>
</template>
