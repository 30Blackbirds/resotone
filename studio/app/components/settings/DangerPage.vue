<script setup lang="ts">
// Danger zone: exporting the project, for its Admins (US-R318), duplicating it,
// for those who may also create projects (US-R319), and moving and deleting it, for the owners of its organisation (US-R045, US-R047). Its other
// Admins are told whom to ask.
import { GTButton, GTIcon } from '@grundtone/vue'
import DuplicateRow from '~/components/settings/DuplicateRow.vue'
import ExportRow from '~/components/settings/ExportRow.vue'
import SettingsPage from '~/components/settings/SettingsPage.vue'

const { t } = useT()
const ws = useWorkspace()
const owned = computed(() => ws.orgs.value.filter((o) => o.role === 'owner' && !o.disabled))
/** The project's organisation, when the person owns it. */
const from = computed(() => owned.value.find((o) => o.id === ws.project.value?.orgId))
const targets = computed(() => owned.value.filter((o) => o !== from.value))
const moving = ref(false)
const deleting = ref(false)
</script>

<template>
  <SettingsPage page="danger" :title="t('Danger zone')">
    <ExportRow />
    <DuplicateRow v-if="ws.project.value && ws.canCreateProject.value" :project="ws.project.value" />
    <div v-if="from && ws.project.value">
      <DangerRow v-if="targets.length" :title="t('Move project')" :text="t('To another organisation you own. Content, keys and addresses for sites stay the same')">
        <GTButton variant="outlined" size="sm" @click="moving = true">{{ t('Move project') }}</GTButton>
      </DangerRow>
      <DangerRow :title="t('Delete {name}', { name: ws.project.value.name })" :text="t('Hides the project and everything in it, and stops its API')">
        <GTButton variant="negative" size="sm" @click="deleting = true">
          <GTIcon name="trash" size="sm" />
          {{ t('Delete project') }}
        </GTButton>
      </DangerRow>
      <ProjectMoveDialog v-if="targets.length" v-model:open="moving" :project="ws.project.value" :from="from" :targets="targets" />
      <ProjectDeleteDialog v-model:open="deleting" :project-id="ws.project.value.id" />
    </div>
    <p v-else class="dz__who">
      {{ t('Only an owner of the organisation can move or delete the project.') }}
      <OrganisationContacts v-if="ws.org.value" :org-id="ws.org.value.id" />
    </p>
  </SettingsPage>
</template>

<style scoped>
.dz__who {
  margin: 0;
}
</style>
