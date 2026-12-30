<script setup lang="ts">
// Creates a list, or renames one (US-R251, US-R252). Fields follow a list that gets
// another technical name; a site's own code does not, so that is said.
import { GTAlert, GTButton, GTInput, GTModal, GTStack, useToast } from '@grundtone/vue'
import CodeList from '~/components/CodeList.vue'
import SaidText from '~/components/SaidText.vue'
import { refName, taxonomyRefusal, useLists, validListName, type FieldRef, type List } from '~/composables/useLists'
import { listName } from '~/utils/names'

const open = defineModel<boolean>('open', { required: true })
const props = defineProps<{
  /** The one to rename; none creates one. */
  list: List | null
  /** The fields that take their choices from it. */
  fields: FieldRef[]
}>()
const emit = defineEmits<{ saved: [list: List] }>()
const { t } = useT()
const toast = useToast()
const api = useLists()

const label = ref('')
const name = ref('')
/** A name that was typed is not proposed over. */
const own = ref(false)
const error = ref('')
const busy = ref(false)
watch(open, (now) => {
  if (!now) return
  label.value = props.list?.label ?? ''
  name.value = props.list?.name ?? ''
  own.value = !!props.list
  error.value = ''
})
watch(label, (l) => {
  if (!own.value) name.value = listName(l)
})
const nameError = computed(() => (name.value && !validListName(name.value) ? t('Lower-case letters, digits and _; starts with a letter.') : ''))
const renames = computed(() => !!props.list && !!name.value && !nameError.value && name.value !== props.list.name)

async function save() {
  if (!validListName(name.value)) {
    error.value = t('Give the list a technical name.')
    return
  }
  // Without a label the list is called by its technical name.
  const called = label.value.trim() || name.value
  busy.value = true
  error.value = ''
  try {
    const saved = props.list
      ? await api.rename(props.list.name, { label: called, ...(renames.value && { name: name.value }) })
      : await api.create(name.value, called)
    toast.success(props.list ? t('List saved') : t('List created'))
    open.value = false
    emit('saved', saved)
  } catch (e) {
    error.value = taxonomyRefusal(t, e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <GTModal v-model:open="open" :title="list ? t('Rename list') : t('New list')">
    <GTStack as="form" @submit.prevent="save">
      <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
      <GTInput v-model="label" :label="t('Label')" name="label" block />
      <GTInput v-model="name" :label="t('Technical name')" name="name" block required :help-text="t('Fields refer to the list by this name.')" :error-text="nameError" @input="own = true" />
      <template v-if="renames">
        <GTAlert v-if="fields.length" variant="info">
          <SaidText :text="t('{follow} {fields}. No document changes.')">
            <template #follow><b>{{ fields.length === 1 ? t('1 field follows:') : t('{n} fields follow:', { n: fields.length }) }}</b></template>
            <template #fields><CodeList :names="fields.map(refName)" /></template>
          </SaidText>
        </GTAlert>
        <GTAlert variant="warning">
          <b><SaidText :text="t('The list is called {name} in the content model.')"><template #name><code>{{ name }}</code></template></SaidText></b>{{ ' ' }}
          <SaidText :text="t('If a site\'s code looks for {name} there, change the code as well.')"><template #name><code>{{ list?.name }}</code></template></SaidText>
        </GTAlert>
      </template>
    </GTStack>
    <template #footer>
      <GTButton variant="outlined" @click="open = false">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" :loading="busy" @click="save">{{ t('Save') }}</GTButton>
    </template>
  </GTModal>
</template>
