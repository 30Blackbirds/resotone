<script setup lang="ts">
// The panel an editor works in, for a page and for a global (US-R113, US-R115
// to US-R117): the fields of the selected component under where it is and what
// can be done to it, or the document's own fields; and the document's
// components at the bottom.
import { GTBreadcrumb, GTIconButton } from '@grundtone/vue'
import FieldForm from '~/components/editor/FieldForm.vue'
import SchemaField from '~/components/SchemaField.vue'
import { COMPONENT_EDITOR, type ComponentEditor } from '~/composables/useComponentEditor'
import { useTargets } from '~/composables/useTargets'
import { useUndoToast } from '~/composables/useUndoToast'
import { fieldLabel } from '~/utils/components'
import { fieldsOf } from '~/utils/editor/componentTree'
import { targetIds } from '~/utils/editor/targets'
import { focusControl } from '~/utils/editor/focusField'
import { SELECTED_PATH } from '~/utils/fieldLayout'
import type { Field } from '~/composables/useResonans'

const props = withDefaults(
  defineProps<{
    editor: ComponentEditor
    fields: Field[]
    /** What the document is called, at the top of the path. */
    title: string
    headingLevel?: 2 | 4
  }>(),
  { headingLevel: 2 },
)
const { t } = useT()
provide(COMPONENT_EDITOR, {
  ...props.editor,
  // The new component is shown in this panel, ready to be filled in.
  async add(...what: Parameters<ComponentEditor['add']>) {
    props.editor.add(...what)
    await nextTick()
    await focusControl(root.value?.querySelector<HTMLElement>('.cp__fields'))
  },
})
provide(SELECTED_PATH, props.editor.selectedPath)

const { selected, trail, blocked, deleted, components, canEdit } = props.editor

// What the whole document points to is read in one call when it opens, so a
// field says at once when its target is gone. Every form shown here shares it.
const targets = useTargets()
watchEffect(() => {
  for (const id of targetIds(props.editor.body.value, { fields: props.fields, components: components.value })) targets.get(id)
})

/** The list at the bottom: the document's first field with components. */
const main = computed(() => props.fields.find((f) => f.type === 'blocks'))
const ownFields = computed(() => props.fields.filter((f) => f !== main.value))

const root = useTemplateRef<HTMLElement>('root')
/** Gives the cursor to the first of these buttons that can take it: the one
 *  pressed may be gone or disabled by what it did. */
async function focusOn(...names: string[]) {
  await nextTick()
  for (const name of names) {
    const el = root.value?.querySelector<HTMLButtonElement>(`[data-act="${name}"]:not(:disabled)`)
    if (el) return el.focus()
  }
}
function move(by: -1 | 1) {
  props.editor.move(by)
  void focusOn(...(by < 0 ? ['up', 'down'] : ['down', 'up']))
}
async function remove() {
  props.editor.remove()
  await focusOn('delete')
  // The document itself has no Delete: the cursor stays in the panel.
  if (!selected.value) root.value?.focus()
}

// "Deleted …" stays for as long as Undo would take back that deletion.
const undoToast = useUndoToast()
let said = ''
const unsay = () => undoToast.dismiss(said)
watch(deleted, (what) => {
  unsay()
  if (what) said = undoToast.show(what, undoDelete)
})
onBeforeUnmount(unsay)
function undoDelete() {
  props.editor.undoDelete()
  void focusOn('delete')
}

/** Where the selected component is, from the document down. */
const path = computed(() => [{ label: props.title, value: '' }, ...trail.value.map((p) => ({ label: p.component._type, value: p.key }))])

// The field in use is the selected one, on the page too.
function onFocus(e: FocusEvent) {
  const path = (e.target as HTMLElement | null)?.closest<HTMLElement>('[data-field-path]')?.dataset.fieldPath
  if (path) props.editor.pickField(path)
}
</script>

<template>
  <div ref="root" class="cp" tabindex="-1">
    <template v-if="selected">
      <GTBreadcrumb class="cp__path" :items="path" :aria-label="t('Path')" @select="(p) => editor.select(String(p.value))" />
      <div class="cp__head">
        <component :is="`h${headingLevel}`" class="cp__name">{{ selected.component._type }}</component>
        <div v-if="canEdit" role="group" :aria-label="selected.component._type" class="cp__acts">
          <GTIconButton icon="chevron-up" size="sm" data-act="up" :label="t('Move up')" :disabled="selected.index === 0" @click="move(-1)" />
          <GTIconButton icon="chevron-down" size="sm" data-act="down" :label="t('Move down')" :disabled="selected.index === selected.siblings - 1" @click="move(1)" />
          <GTIconButton icon="copy" size="sm" :label="t('Duplicate')" @click="editor.duplicate()" />
          <GTIconButton icon="trash" size="sm" data-act="delete" :label="t('Delete')" @click="remove" />
        </div>
      </div>
      <p role="alert" class="cp__blocked">{{ blocked }}</p>
      <FieldForm
        :key="selected.key"
        class="cp__fields"
        :fields="fieldsOf(selected.component._type, components)"
        :values="selected.component"
        :path="selected.path"
        :block-defs="components"
        @focusin="onFocus"
        @update="editor.setField"
      />
    </template>
    <FieldForm
      v-else-if="ownFields.length"
      :fields="ownFields"
      :values="editor.body.value"
      :block-defs="components"
      @focusin="onFocus"
      @update="editor.setField"
    />

    <div v-if="main" class="cp__body">
      <SchemaField
        :field="main"
        :path="main.name"
        :heading="t('{field} of {title}', { field: fieldLabel(main), title })"
        :model-value="editor.body.value[main.name]"
        :block-defs="components"
      />
    </div>
  </div>
</template>

<style scoped>
.cp {
  min-width: 0;
}
.cp:focus {
  outline: none;
}
.cp__path {
  margin-bottom: 4px;
  overflow-wrap: anywhere;
}
.cp__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 8px;
}
.cp__name {
  flex: 1;
  min-width: 0;
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  overflow-wrap: anywhere;
}
.cp__acts {
  display: flex;
  gap: 4px;
}
.cp__blocked {
  margin: 0 0 8px;
  font-size: 13px;
  color: var(--rz-danger);
}
.cp__blocked:empty {
  display: none;
}
.cp__body {
  margin-top: 24px;
  padding-top: 16px;
  border-top: 1px solid var(--rz-border);
}
.cp__body:first-child {
  margin-top: 0;
  padding-top: 0;
  border-top: 0;
}
</style>
