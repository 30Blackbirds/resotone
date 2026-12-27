<script setup lang="ts">
// Whom to ask when a role is too low (US-R028): the names of the
// organisation's owners and admins, never an email. With `work`, for what only
// an owner or admin of the organisation can do, it also says when there is no
// owner to ask (US-R064). Says nothing when they cannot be read, since the
// message beside it already says what is wrong.
import type { Contact } from '~/composables/useOrganisations'

const props = defineProps<{ orgId: string; work?: boolean }>()
const { t } = useT()
/** null until they are read, and when they cannot be. */
const contacts = ref<Contact[] | null>(null)
watch(
  () => props.orgId,
  async (id) => {
    contacts.value = null
    const list = await useOrganisations().contacts(id).catch(() => null)
    if (props.orgId === id) contacts.value = list
  },
  { immediate: true },
)
const names = computed(() => contacts.value?.map((c) => c.displayName).join(', '))
const ownerless = computed(() => props.work && contacts.value && !contacts.value.some((c) => c.role === 'owner'))
</script>

<template>
  <span v-if="names || ownerless">
    <template v-if="names">{{ t('Owners and admins: {names}', { names }) }}</template>
    <template v-if="ownerless">{{ names ? '. ' : '' }}{{ t('This organisation has no owner. Ask the administrator of this installation to name one.') }}</template>
  </span>
</template>
