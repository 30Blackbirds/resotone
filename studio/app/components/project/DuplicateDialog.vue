<script setup lang="ts">
// Duplicates a project (US-R319): its name, its address, and whether the pages
// and the media come along. The new project opens at once, and says itself how
// far it is.
import { GTAlert, GTButton, GTCheckbox, GTInput, GTModal } from '@grundtone/vue'
import type { ProjectDuplicate } from '~/composables/useOrganisations'
import { addressFrom, addressRefusal, changeRefusal } from '~/utils/organisations'
import { errorCode } from '~/utils/shell'
import type { WorkspaceProject } from '~/utils/workspace'

const props = defineProps<{
  project: WorkspaceProject
  /** Whether the storage can copy files. */
  contentAvailable: boolean
  /** A copy that failed, to try again. */
  again?: ProjectDuplicate | null
}>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useT()
const ws = useWorkspace()
const api = useOrganisations()
const tellReady = useCopyReady()

const name = ref('')
/** The address as typed; until then it follows the name. */
const typedAddress = ref<string | null>(null)
const address = computed({ get: () => typedAddress.value ?? addressFrom(name.value), set: (v) => (typedAddress.value = v) })
const content = ref(false)
const busy = ref(false)
const error = ref('')
const addressError = ref('')
watch(
  open,
  (o) => {
    if (!o) return
    name.value = props.again?.name ?? ''
    typedAddress.value = props.again?.slug ?? null
    content.value = props.contentAvailable && props.again?.content === true
    error.value = addressError.value = ''
  },
  { immediate: true },
)
watch(address, () => (addressError.value = ''))
function close() {
  if (!busy.value) open.value = false
}

async function duplicate() {
  const n = name.value.trim()
  if (!n || busy.value) return
  busy.value = true
  error.value = ''
  try {
    const made = await api.duplicateProject(props.project.id, { name: n, slug: address.value.trim(), content: content.value })
    track('project.duplicate_requested', { content: content.value ? 'yes' : 'no' })
    open.value = false
    await ws.loadMe()
    // A small one may be ready already. Then nobody shows how far it is, and
    // it opens on its home page.
    const copy = ws.org.value?.projects.find((p) => p.id === made.id)
    await ws.openProject(copy ?? { id: made.id, name: made.name, orgId: made.orgId, role: 'admin', copying: made.copying })
    if (copy && !copy.copying) await tellReady(copy, props.project.id)
  } catch (e) {
    addressError.value = addressRefusal(t, e)
    if (!addressError.value) error.value = errorCode(e) === 'project_duplicating' ? t('A copy of this project is already being made.') : changeRefusal(t, e)
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <GTModal :open="open" :title="t('Duplicate {name}', { name: project.name })" @update:open="(v: boolean) => !v && close()">
    <form id="duplicate-project" class="du" novalidate @submit.prevent="duplicate">
      <p class="du__p">{{ t('Copies components, lists, tags, global settings, languages and media rules. Members, API keys, webhooks and preview addresses are not copied.') }}</p>
      <GTInput v-model="name" :label="t('Name')" :maxlength="100" required block autocomplete="off" />
      <GTInput
        v-model="address"
        :label="t('Address in Studio')"
        :help-text="t('Lowercase letters, digits and dashes')"
        :error-text="addressError"
        block
        autocomplete="off"
      />
      <GTCheckbox
        v-if="contentAvailable"
        v-model="content"
        name="content"
        :label="t('Copy the content too')"
        :help-text="t('Pages and media. Every page arrives as a draft. Media files are stored twice.')"
      />
      <p v-else class="du__p">{{ t('The content cannot be copied here: the storage of this installation cannot read its files back.') }}</p>
      <GTAlert v-if="error" variant="error" role="alert">{{ error }}</GTAlert>
    </form>
    <template #footer>
      <GTButton variant="secondary" size="sm" :disabled="busy" @click="close">{{ t('Cancel') }}</GTButton>
      <GTButton variant="primary" size="sm" type="submit" form="duplicate-project" :loading="busy" :disabled="!name.trim()">{{ t('Duplicate') }}</GTButton>
    </template>
  </GTModal>
</template>

<style scoped>
.du {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.du__p {
  margin: 0;
  color: var(--rz-text-muted);
}
</style>
