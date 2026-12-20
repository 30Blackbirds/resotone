<script setup lang="ts">
// Lists and tags, where the datasources placeholder was. The two overlays are
// self-contained: the shell can host them as overlays and drop this page and
// its route. Until then the existing navigation link lands here.
import ListsOverlay from '~/components/taxonomy/ListsOverlay.vue'
import TagsOverlay from '~/components/taxonomy/TagsOverlay.vue'

const { locale } = useT()
</script>

<template>
  <div class="tx">
    <ListsOverlay :locale="locale" />
    <TagsOverlay />
  </div>
</template>

<style scoped>
.tx {
  display: grid;
  gap: var(--space-2xl);
  max-width: 7var(--space-xl) /* TODO(grundtone): no content-width token */;
}
</style>
