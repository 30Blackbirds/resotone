<script setup lang="ts">
// Asks before a value of a list is deleted (US-R255): how many documents use
// it, where, and what becomes of them. Deleting sends back what stands for
// exactly those documents; when they are others by then, it asks again.
import { GTAlert, GTStack, useToast } from '@grundtone/vue'
import ConfirmDialog from '~/components/ConfirmDialog.vue'
import CodeList from '~/components/CodeList.vue'
import UsedValues from '~/components/model/UsedValues.vue'
import SaidText from '~/components/SaidText.vue'
import FieldLink from '~/components/taxonomy/FieldLink.vue'
import { useContentLanguages } from '~/composables/useContentLanguages'
import { entryName, refName, refusalData, taxonomyRefusal, useLists, type EntryUse, type FieldRef, type ListEntry } from '~/composables/useLists'

const open = defineModel<boolean>('open', { required: true })
const props = defineProps<{
  /** The technical name of the list. */
  list: string
  entry: ListEntry
  /** Who uses the value, as it was when the question was asked. */
  use: EntryUse
  /** The fields that take their choices from the list. */
  fields: FieldRef[]
}>()
const emit = defineEmits<{ deleted: [] }>()
const { t, locale } = useT()
const { main } = useContentLanguages()
const toast = useToast()
const api = useLists()

const use = ref(props.use)
const again = ref(false)
const busy = ref(false)
watch(open, (now) => {
  if (!now) return
  use.value = props.use
  again.value = false
})

const name = computed(() => entryName(props.entry, locale.value, main.value))
const named = computed(() => (name.value === props.entry.value ? '' : ` (${name.value})`))

async function remove() {
  busy.value = true
  try {
    await api.removeEntry(props.list, props.entry.value, use.value.confirm)
    toast.success(t('Value deleted'))
    open.value = false
    emit('deleted')
  } catch (e) {
    const now = refusalData(e).use
    if (now) {
      use.value = now
      again.value = true
    } else {
      open.value = false
      toast.error(taxonomyRefusal(t, e))
    }
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <ConfirmDialog
    action="delete_value"
    v-model:open="open"
    :title="t('Delete the value {value}?', { value: entry.value })"
    :confirm-label="t('Delete the value')"
    :cancel-label="t('Cancel')"
    :loading="busy"
    destructive
    @confirm="remove"
  >
    <GTStack class="dv">
      <UsedValues
        v-if="use.documents"
        :values="[{ key: entry.value, value: entry.value, name, documents: use.documents, live: use.live }]"
        :again="again"
        :until="t('until an editor picks another value in each.')"
      >
        <p v-if="use.fields.length">
          <SaidText :text="t('They use it in {fields}.')"><template #fields><CodeList :names="use.fields.map(refName)" /></template></SaidText>
        </p>
      </UsedValues>
      <template v-else>
        <p><SaidText :text="t('No document uses {value}.')"><template #value><code>{{ entry.value }}</code>{{ named }}</template></SaidText></p>
        <p v-if="fields.length">
          <SaidText :text="t('After this, editors cannot choose it in {fields}.')"><template #fields><CodeList :names="fields.map(refName)" /></template></SaidText>
        </p>
      </template>
      <GTAlert v-for="field in use.defaults" :key="refName(field)" variant="warning">
        <SaidText :text="t('{value} is also the default value of {field}. Choose another default there.')">
          <template #value><code>{{ entry.value }}</code></template>
          <template #field><FieldLink :field="field" /></template>
        </SaidText>
      </GTAlert>
    </GTStack>
  </ConfirmDialog>
</template>

<style scoped>
.dv p {
  margin: 0;
}
</style>
