<script setup lang="ts">
// Stands in place of the pages of a project that is being copied from another
// (US-R319), and says how far it is. The copy is made on the server, so the
// person can leave; when it is ready, the project opens by itself.
import { GTCard, GTMeter } from '@grundtone/vue'
import type { WorkspaceProject } from '~/utils/workspace'

const props = defineProps<{ project: WorkspaceProject }>()
const { t } = useT()
const ws = useWorkspace()
const tellReady = useCopyReady()
const percent = computed(() => props.project.copying?.percent ?? 0)
useHead({ title: () => props.project.name })

const { id, name, copying } = props.project
const follow = useFollow(async () => {
  await ws.followCopy()
  const open = ws.project.value
  if (open?.id !== id) return false
  if (open.copying) return true
  await tellReady({ id, name }, copying!.from)
  return false
})
onMounted(follow)
</script>

<template>
  <div class="rz-desk__page">
    <GTCard variant="window" :title="project.name" class="rz-win">
      <h1 class="cp__h">{{ t('Copying') }}</h1>
      <GTMeter :value="percent" :label="t('Copying')" />
      <p class="cp__p">{{ t('{percent} % done. You can leave this page. The project opens when it is ready.', { percent }) }}</p>
    </GTCard>
  </div>
</template>

<style scoped>
.cp__h {
  margin: 0 0 16px;
  font-size: 22px;
  line-height: 28px;
  font-weight: 500;
  color: var(--rz-text);
}
.cp__p {
  margin: 8px 0 0;
  color: var(--rz-text-muted);
}
</style>
