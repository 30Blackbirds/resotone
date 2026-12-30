<script setup lang="ts">
// What it means that choices documents use are removed (US-R231, US-R255): how
// many use each, how many of them are live, and what becomes of them. The slot
// is for what more there is to say about where they are used.
import { GTAlert, GTStack } from '@grundtone/vue'
import CountList from '~/components/CountList.vue'

export interface UsedValue {
  key: string
  value: string
  name: string
  documents: number
  live: number
  /** Said when the values are of more than one field. */
  where?: string
}

const props = defineProps<{
  values: UsedValue[]
  /** The documents are others than the ones confirmed a moment ago. */
  again?: boolean
  /** What an editor has to do, after "They cannot be published again". */
  until: string
}>()
const { t } = useT()
const lines = computed(() => props.values.map((v) => ({ ...v, n: v.documents })))
const uses = (n: number) => (n === 1 ? t('document uses') : t('documents use'))
const live = (n: number, all: number) => (!n ? t('None of them is live') : all === 1 ? t('It is live') : n === 1 ? t('1 of them is live') : t('{n} of them are live', { n }))
</script>

<template>
  <GTStack class="uv">
    <GTAlert v-if="again" variant="warning" role="alert">{{ t('A document was saved in the meantime, so the numbers are others now. Nothing is saved yet.') }}</GTAlert>
    <CountList v-slot="{ line }" :lines="lines">
      {{ uses(line.documents) }} <code>{{ line.value }}</code>{{ line.name === line.value ? '' : ` (${line.name})` }}{{ line.where ? ` ${t('in {field}', { field: line.where })}` : '' }}. {{ live(line.live, line.documents) }}
    </CountList>
    <slot />
    <p>{{ t('The value stays in those documents, and live pages stay up as they are.') }}</p>
    <GTAlert variant="warning"><b>{{ t('They cannot be published again') }}</b> {{ until }}</GTAlert>
  </GTStack>
</template>

<style scoped>
.uv p {
  margin: 0;
}
</style>
