<script setup lang="ts">
// TODO(grundtone): replace with GTFolderList when grundtone ships it (requested
// from the grundtone line). The library's folders, one level deep: "All media",
// then each folder with its count. A folder is a drop target for dragged files
// (US-R281). Create, rename and delete belong to people who may edit.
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
  drop: [string | null, string]
}>()
const { t } = useT()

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

const over = ref<string | null | undefined>(undefined)
function onDrop(e: DragEvent, folder: string | null) {
  over.value = undefined
  const id = e.dataTransfer?.getData('application/x-resotone-asset')
  if (id && props.canEdit) emit('drop', folder, id)
}
</script>

<template>
  <nav class="mfl" :aria-label="t('Folders')">
    <ul>
      <li>
        <button
          type="button"
          class="mfl__item"
          :class="{ 'is-on': selected === null, 'is-over': over === null }"
          :aria-current="selected === null ? 'true' : undefined"
          @click="emit('select', null)"
          @dragover.prevent="over = null"
          @dragleave="over = undefined"
          @drop.prevent="onDrop($event, null)"
        >
          {{ t('All media') }}
        </button>
      </li>
      <li v-for="f in folders" :key="f.id">
        <form v-if="naming === f.id" class="mfl__form" @submit.prevent="submit">
          <input v-model="name" class="mfl__input" maxlength="80" :aria-label="t('Folder name')" @keydown.esc="naming = null" />
        </form>
        <div v-else class="mfl__row">
          <button
            type="button"
            class="mfl__item"
            :class="{ 'is-on': selected === f.id, 'is-over': over === f.id }"
            :aria-current="selected === f.id ? 'true' : undefined"
            @click="emit('select', f.id)"
            @dragover.prevent="over = f.id"
            @dragleave="over = undefined"
            @drop.prevent="onDrop($event, f.id)"
          >
            <span class="mfl__name">{{ f.name }}</span>
            <span class="mfl__count">{{ f.count }}</span>
          </button>
          <template v-if="canEdit && selected === f.id">
            <button type="button" class="mfl__act" @click="startRename(f)">{{ t('Rename') }}</button>
            <button type="button" class="mfl__act" @click="emit('remove', f)">{{ t('Delete') }}</button>
          </template>
        </div>
      </li>
    </ul>
    <form v-if="naming === 'new'" class="mfl__form" @submit.prevent="submit">
      <input v-model="name" class="mfl__input" maxlength="80" :placeholder="t('Folder name')" :aria-label="t('Folder name')" @keydown.esc="naming = null" />
    </form>
    <button v-else-if="canEdit" type="button" class="mfl__new" @click="startNew">{{ t('+ New folder') }}</button>
  </nav>
</template>

<style scoped>
.mfl ul {
  list-style: none;
  margin: 0;
  padding: 0;
}
.mfl__row {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}
.mfl__item {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  width: 100%;
  font: inherit;
  font-size: 13px;
  text-align: left;
  padding: 6px 10px;
  border: 1px solid transparent;
  border-radius: 6px;
  background: none;
  cursor: pointer;
  color: inherit;
}
.mfl__item:hover {
  background: var(--rz-surface-2, #ece9e2);
}
.mfl__item.is-on {
  background: var(--rz-surface-2, #ece9e2);
  font-weight: 600;
}
.mfl__item.is-over {
  border-color: var(--rz-primary, #dc3545);
}
.mfl__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.mfl__count {
  color: var(--rz-text-muted, #5c636a);
  font-variant-numeric: tabular-nums;
}
.mfl__act,
.mfl__new {
  font: inherit;
  font-size: 12px;
  background: none;
  border: 0;
  padding: 2px 10px;
  color: var(--rz-text-muted, #5c636a);
  text-decoration: underline;
  cursor: pointer;
}
.mfl__new {
  margin-top: 6px;
}
.mfl__input {
  width: 100%;
  font: inherit;
  font-size: 13px;
  padding: 5px 9px;
  border: 1px solid var(--rz-border, #dee2e6);
  border-radius: 6px;
}
</style>
