<script setup lang="ts">
// The library's folders, one level deep (GTFolderList): "All media", then each
// folder with its count. A folder takes files dragged from the grid
// (US-R281). Create, rename and delete belong to people who may edit; the
// current folder offers them.
import { GTButton, GTIcon, GTFolderList, type FolderDropDetail, type MediaId } from '@grundtone/vue'
import type { MediaFolder } from '~/utils/media'

const props = defineProps<{
  folders: MediaFolder[]
  selected: string | null
  canEdit: boolean
}>()
const emit = defineEmits<{
  select: [string | null]
  create: [string]
  rename: [string, string]
  remove: [MediaFolder]
  drop: [string | null, string[]]
}>()
const { t } = useT()

const items = computed(() => props.folders.map((f) => ({ id: f.id, name: f.name, count: f.count })))

const naming = ref<'new' | string | null>(null)
const name = ref('')

function startNew() {
  naming.value = 'new'
  name.value = ''
}
function startRename(f: MediaFolder) {
  naming.value = f.id
  name.value = f.name
}
function submit() {
  const n = name.value.trim()
  if (n) {
    if (naming.value === 'new') emit('create', n)
    else if (naming.value) emit('rename', naming.value, n)
  }
  naming.value = null
}

const folderOf = (id: MediaId) => props.folders.find((f) => f.id === id)
function onDrop(d: FolderDropDetail) {
  if (props.canEdit && d.payload.ids.length) emit('drop', d.folderId === null ? null : String(d.folderId), d.payload.ids.map(String))
}
</script>

<template>
  <div class="mfl">
    <GTFolderList
      :items="items"
      :current="selected"
      :all-label="t('All media')"
      :label="t('Folders')"
      :count-label="(n: number) => t('{n} files', { n })"
      :droppable="canEdit"
      @select="(id: MediaId | null) => emit('select', id === null ? null : String(id))"
      @drop="onDrop"
    >
      <template #actions="{ item }">
        <template v-if="canEdit && selected === item.id && folderOf(item.id)">
          <GTButton type="button" variant="link" size="sm" @click="startRename(folderOf(item.id)!)">{{ t('Rename') }}</GTButton>
          <GTButton type="button" variant="link" size="sm" @click="emit('remove', folderOf(item.id)!)">{{ t('Delete') }}</GTButton>
        </template>
      </template>
    </GTFolderList>
    <form v-if="naming" class="mfl__form" @submit.prevent="submit">
      <input
        v-model="name"
        class="mfl__input"
        maxlength="80"
        :placeholder="t('Folder name')"
        :aria-label="naming === 'new' ? t('Folder name') : t('New name for {name}', { name: folderOf(naming)?.name ?? '' })"
        @keydown.esc="naming = null"
      />
    </form>
    <GTButton v-else-if="canEdit" type="button" variant="link" size="sm" class="mfl__new" @click="startNew"><GTIcon name="plus" size="sm" /> {{ t('New folder') }}</GTButton>
  </div>
</template>

<style scoped>
.mfl__new,
.mfl__form {
  margin-top: 6px;
}
.mfl__input {
  width: 100%;
  font: inherit;
  font-size: 13px;
  padding: 5px 9px;
  border: 1px solid var(--rz-border);
  border-radius: 6px;
}
</style>
