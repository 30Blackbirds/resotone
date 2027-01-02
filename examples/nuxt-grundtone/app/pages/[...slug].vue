<script setup lang="ts">
import type { Asset } from '@resotone/nuxt'

interface PageData {
  title: string
  seoTitle?: string
  seoDescription?: string
  shareImage?: Asset
}

const { path } = useRoute()
const { language, slug } = readAddress(path)
const page = await useResotonePage<PageData>(slug, { locale: language })
const site = await useSite()

const blocks = computed(() => page.value.components ?? [])
/** The title of the page in Resotone is for the editors, and has one language. */
const title = computed(() => page.value.data.seoTitle ?? page.value.data.title)

const description = () => page.value.data.seoDescription ?? site.value.description
const image = () => page.value.data.shareImage ?? site.value.shareImage
useSeoMeta({
  title,
  description,
  ogTitle: title,
  ogDescription: description,
  ogImage: () => image()?.url,
  ogImageAlt: () => image()?.alt,
  twitterCard: 'summary_large_image',
})

const origin = useRuntimeConfig().public.siteUrl || useRequestURL().origin
const absolute = (language: Language) => new URL(addressOf(page.value.slug, language), origin).href
useHead({
  link: () => [
    { rel: 'canonical', href: absolute(language) },
    ...(Object.keys(languages) as Language[]).map((other) => ({ rel: 'alternate' as const, hreflang: other, href: absolute(other) })),
    { rel: 'alternate', hreflang: 'x-default', href: absolute('en') },
  ],
  script: () => {
    const questions = questionsData(blocks.value)
    return questions ? [{ type: 'application/ld+json', innerHTML: questions }] : []
  },
})
</script>

<template>
  <div>
    <h1 v-if="blocks[0]?._type !== 'hero'" class="wrap page-title">{{ title }}</h1>
    <BlockList :blocks="blocks" />
  </div>
</template>
