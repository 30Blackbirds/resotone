<script setup lang="ts">
// Asks before choices that documents use are removed (US-R231): how many use
// each, how many of them are live, and what it means. Confirming sends back
// what stands for exactly those documents.
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import UsedValues from '~/components/model/UsedValues.vue'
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

const choices = computed(() => props.fields.flatMap((f) => f.choices.map((c) => ({ ...c, key: `${f.field} ${c.value}`, name: props.nameOf(f.field, c.value), where: props.fields.length > 1 ? f.field : '' }))))
const one = computed(() => choices.value.length === 1)
const title = computed(() => (one.value ? t('Remove the choice {value}?', { value: choices.value[0]!.value }) : t('Remove {n} choices?', { n: choices.value.length })))

const confirm = () => emit('confirm', Object.fromEntries(props.fields.map((f) => [f.field, f.confirm])))
</script>

<template>
  <ConfirmDialog
    action="remove_choices"
    v-model:open="open"
    :title="title"
    :confirm-label="one ? t('Remove the choice and save') : t('Remove the choices and save')"
    :cancel-label="t('Cancel')"
    destructive
    :loading="loading"
    @confirm="confirm"
  >
    <UsedValues :values="choices" :again="again" :until="t('until an editor picks another choice in each.')" />
  </ConfirmDialog>
</template>
