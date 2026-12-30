<script setup lang="ts">
// Technical names in a sentence: "a, b and c", each as code.
import SaidText from '~/components/SaidText.vue'

const props = defineProps<{ names: string[] }>()
const { t } = useT()
const last = computed(() => props.names.at(-1) ?? '')
const others = computed(() => props.names.slice(0, -1))
</script>

<template>
  <code v-if="!others.length">{{ last }}</code>
  <SaidText v-else :text="t('{list} and {last}')">
    <template #list><template v-for="(name, i) in others" :key="name">{{ i ? ', ' : '' }}<code>{{ name }}</code></template></template>
    <template #last><code>{{ last }}</code></template>
  </SaidText>
</template>
