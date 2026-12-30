<script setup lang="ts">
// Asks before choices that documents use are removed (US-R231): how many use
// each, how many of them are live, and what it means. Confirming sends back
// what stands for exactly those documents.
import { GTAlert, GTConfirmDialog, GTStack } from '@grundtone/vue'
import type { RemovedChoices } from '~/composables/useComponents'

const open = defineModel<boolean>('open', { required: true })
const props = defineProps<{
  fields: RemovedChoices[]
  /** What a choice of a field is called; its value when it has no name. */
  nameOf: (field: string, value: string) => string
  /** The documents are others than the ones confirmed a moment ago. */
  again?: boolean
  loading?: boolean
}>()
const emit = defineEmits<{ confirm: [confirmed: Record<string, string>] }>()
const { t } = useT()

const choices = computed(() => props.fields.flatMap((f) => f.choices.map((c) => ({ ...c, field: f.field, name: props.nameOf(f.field, c.value) }))))
const one = computed(() => choices.value.length === 1)
const title = computed(() => (one.value ? t('Remove the choice {value}?', { value: choices.value[0]!.value }) : t('Remove {n} choices?', { n: choices.value.length })))
const uses = (n: number) => (n === 1 ? t('document uses') : t('documents use'))
const live = (n: number, all: number) => (!n ? t('None of them is live') : all === 1 ? t('It is live') : n === 1 ? t('1 of them is live') : t('{n} of them are live', { n }))

const confirm = () => emit('confirm', Object.fromEntries(props.fields.map((f) => [f.field, f.confirm])))
</script>

<template>
  <GTConfirmDialog
    v-model:open="open"
    :title="title"
    :confirm-label="one ? t('Remove the choice and save') : t('Remove the choices and save')"
    :cancel-label="t('Cancel')"
    destructive
    :loading="loading"
    @confirm="confirm"
  >
    <GTStack class="rc">
      <GTAlert v-if="again" variant="warning" role="alert">{{ t('A document was saved in the meantime, so the numbers are others now. Nothing is saved yet.') }}</GTAlert>
      <ul class="rc__list">
        <li v-for="c in choices" :key="`${c.field} ${c.value}`">
          <b class="rc__n">{{ c.documents }}</b>
          <span>{{ uses(c.documents) }} <code>{{ c.value }}</code>{{ c.name === c.value ? '' : ` (${c.name})` }}{{ fields.length > 1 ? ` ${t('in {field}', { field: c.field })}` : '' }}. {{ live(c.live, c.documents) }}</span>
        </li>
      </ul>
      <p>{{ t('The value stays in those documents, and live pages stay up as they are.') }}</p>
      <GTAlert variant="warning"><b>{{ t('They cannot be published again') }}</b> {{ t('until an editor picks another choice in each.') }}</GTAlert>
    </GTStack>
  </GTConfirmDialog>
</template>

<style scoped>
.rc p {
  margin: 0;
}
.rc__list {
  display: grid;
  gap: 6px;
  max-height: 240px;
  margin: 0;
  padding: 0;
  overflow: auto;
  overflow-wrap: anywhere;
  list-style: none;
}
.rc__list li {
  display: grid;
  grid-template-columns: 44px minmax(0, 1fr);
  gap: 10px;
  align-items: baseline;
}
.rc__n {
  font-size: 20px;
  text-align: right;
}
</style>
