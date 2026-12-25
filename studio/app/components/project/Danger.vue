<script setup lang="ts">
// Moving and deleting the project, for the owners of its organisation: a
// project's own admins get neither (US-R045, US-R047).
import { GTButton, GTIcon } from '@grundtone/vue'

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
  <section v-if="from && ws.project.value" class="pd">
    <h2 class="pd__h">{{ t('Danger zone') }}</h2>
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
  </section>
</template>

<style scoped>
.pd {
  margin-top: 32px;
}
.pd__h {
  margin: 0;
  font-size: 18px;
}
</style>
