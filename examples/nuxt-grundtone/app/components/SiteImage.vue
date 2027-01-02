<script setup lang="ts">
import type { Asset } from '@resotone/nuxt'

/** An image from Resotone. `sizes` says how wide it is shown, so the browser can take the right file. */
defineProps<{ asset: Asset; sizes: string; /** The first image a visitor sees. */ first?: boolean }>()
</script>

<template>
  <picture>
    <source v-if="asset.srcset?.avif" type="image/avif" :srcset="asset.srcset.avif" :sizes="sizes" />
    <source v-if="asset.srcset" type="image/webp" :srcset="asset.srcset.webp" :sizes="sizes" />
    <img
      :src="asset.url"
      :alt="asset.alt"
      :width="asset.width"
      :height="asset.height"
      :loading="first ? 'eager' : 'lazy'"
      :fetchpriority="first ? 'high' : undefined"
    />
  </picture>
</template>
