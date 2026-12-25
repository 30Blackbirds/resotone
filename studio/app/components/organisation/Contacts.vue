<script setup lang="ts">
// Whom to ask when a role is too low (US-R028): the names of the
// organisation's owners and admins, never an email. Says nothing when they
// cannot be read, since the message beside it already says what is wrong.
import type { Contact } from '~/composables/useOrganisations'

const props = defineProps<{ orgId: string }>()
const { t } = useT()
const contacts = ref<Contact[]>([])
watch(
  () => props.orgId,
  async (id) => {
    contacts.value = []
    const list = await useOrganisations().contacts(id).catch(() => [])
    if (props.orgId === id) contacts.value = list
  },
  { immediate: true },
)
const names = computed(() => contacts.value.map((c) => c.displayName).join(', '))
</script>

<template>
  <span v-if="names">{{ t('Owners and admins: {names}', { names }) }}</span>
</template>
