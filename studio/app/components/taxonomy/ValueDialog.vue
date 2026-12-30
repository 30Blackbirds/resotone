<script setup lang="ts">
// Adds a value to a list, or edits one (US-R253). A name for each
// language of the project; names in other languages are kept and not shown. The
// value itself can be changed only while nothing uses it.
import { GTAlert, GTButton, GTInput, GTModal, GTStack, useToast } from '@grundtone/vue'
import { heldBy, taxonomyRefusal, useLists, type EntryUse, type ListEntry } from '~/composables/useLists'

const open = defineModel<boolean>('open', { required: true })
const props = defineProps<{
  list: string
  /** The one to edit; none adds one. */
  entry: ListEntry | null
  /** Who uses it. */
  use: EntryUse | null
  languages: readonly string[]
}>()
const emit = defineEmits<{ saved: [] }>()
const { t } = useT()
const toast = useToast()
const api = useLists()

const value = ref('')
const names = ref<Record<string, string>>({})
const error = ref('')
const busy = ref(false)
watch(open, (now) => {
  if (!now) return
  value.value = props.entry?.value ?? ''
  names.value = Object.fromEntries(props.languages.map((l) => [l, props.entry?.names[l] ?? '']))
  error.value = ''
}, { immediate: true })

const locked = computed(() => (props.use && (props.use.documents || props.use.defaults.length) ? heldBy(t, props.use) : ''))
const hint = computed(() => (props.entry ? t('What documents store. No document uses it yet, so it can still be changed.') : t('What documents store. It cannot be changed once documents use it.')))

async function save() {
  const v = value.value.trim()
  if (!v) {
    error.value = t('A value is required.')
    return
  }
  const said = Object.fromEntries(Object.entries({ ...props.entry?.names, ...names.value }).filter(([, name]) => name.trim()))
  busy.value = true
  error.value = ''
  try {
    if (props.entry) await api.updateEntry(props.list, props.entry.value, { names: said, ...(v !== props.entry.value && { value: v }) })
    else await api.addEntries(props.list, [{ value: v, names: said }])
    open.value = false
    toast.success(t('Value saved'))
    emit('saved')
  } catch (e) {
    error.value = taxonomyRefusal(t, e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <GTModal v-model:open="open" :title="entry ? t('Edit value') : t('Add value')">
    <GTStack as="form" @submit.prevent="save">
      <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
      <div v-if="locked" class="vd">
        <span class="rz-field__label">{{ t('Value') }}</span>
        <code>{{ entry?.value }}</code>
        <p class="rz-field__hint">{{ locked }}</p>
      </div>
      <GTInput v-else v-model="value" :label="t('Value')" name="value" block required :help-text="hint" />
      <GTInput v-for="lang in languages" :key="lang" v-model="names[lang]" :label="t('Name ({lang})', { lang })" :name="`name-${lang}`" block />
      <GTAlert v-if="locked" variant="info"><b>{{ t('Is the value itself wrong?') }}</b> {{ use?.documents ? t('Add the right one, choose it in the documents, and delete this one.') : t('Add the right one, make it the default, and delete this one.') }}</GTAlert>
    </GTStack>
    <template #footer>
      <GTButton variant="outlined" @click="open = false">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" :loading="busy" @click="save">{{ t('Save') }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.vd {
  display: grid;
  gap: 4px;
  overflow-wrap: anywhere;
}
.vd p {
  margin: 0;
}
</style>
